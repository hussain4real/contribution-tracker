<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Ai\Agents\FamilyAssistant;
use App\Http\Requests\RenameAiConversationRequest;
use App\Http\Requests\StreamAiChatRequest;
use App\Http\Requests\TranscribeAudioRequest;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\User;
use App\Services\AiToolApprovals;
use App\Services\FamilyEntitlements;
use Illuminate\Database\Query\Builder;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use Inertia\Inertia;
use Inertia\Response;
use Laravel\Ai\Enums\Lab;
use Laravel\Ai\Files\Base64Audio;
use Laravel\Ai\Providers\OpenAiProvider;
use Laravel\Ai\Providers\Provider;
use Laravel\Ai\Responses\StreamableAgentResponse;
use Laravel\Ai\Transcription;
use Symfony\Component\HttpFoundation\Response as HttpResponse;

use function Illuminate\Support\defer;

class AiChatController extends Controller
{
    private const int STREAM_MAX_EXECUTION_SECONDS = 120;

    private const int MIN_TRANSCRIPTION_AUDIO_BYTES = 4096;

    private const float MIN_TRANSCRIPTION_AUDIO_LEVEL = 0.01;

    /**
     * Normalize stored JSON activity payloads to indexed arrays.
     *
     * @return array<int, array<string, mixed>>
     */
    private function normalizeActivityPayload(?string $payload): array
    {
        $decoded = json_decode($payload ?? '[]', true);

        if (! is_array($decoded)) {
            return [];
        }

        $activities = [];

        foreach ($decoded as $activity) {
            $activity = $this->stringKeyedArray($activity);

            if ($activity !== null) {
                $activities[] = $activity;
            }
        }

        return $activities;
    }

    /**
     * @return array<int, array<string, mixed>>
     */
    private function messageToolCalls(object $message): array
    {
        $calls = [];

        foreach ($this->normalizeActivityPayload($this->nullableString($message->steps ?? null)) as $step) {
            foreach ($this->normalizeActivityPayload(json_encode($step['tool_calls'] ?? [], JSON_THROW_ON_ERROR)) as $call) {
                $calls[] = $call;
            }
        }

        return $calls !== [] ? $calls : $this->normalizeActivityPayload($this->nullableString($message->tool_calls ?? null));
    }

    /**
     * @return array<int, array<string, mixed>>
     */
    private function messageToolResults(object $message): array
    {
        $results = array_values(array_filter($this->messageToolCalls($message), fn (array $call): bool => array_key_exists('result', $call)
            || ($call['denied'] ?? false) === true
            || ($call['failed'] ?? false) === true));

        return $results !== [] ? $results : $this->normalizeActivityPayload($this->nullableString($message->tool_results ?? null));
    }

    /**
     * Display the AI chat page with conversation history.
     */
    public function index(Request $request): Response
    {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;
        if (! $family instanceof Family) {
            return Inertia::render('Ai/Chat', ['conversations' => [], 'messages' => [], 'memberNames' => []]);
        }
        $approvals = app(AiToolApprovals::class);
        $membership = $approvals->membership($user, $family);

        $conversations = $approvals->conversations($membership)->latest('updated_at')->limit(50)->get(['id', 'title', 'updated_at']);
        $history = $approvals->conversations($user)->latest('updated_at')->limit(50)->get(['id', 'title', 'updated_at'])
            ->map(fn (object $row): array => ['id' => $row->id, 'title' => $row->title, 'updated_at' => $row->updated_at, 'read_only' => true]);

        $messages = [];
        $pendingApproval = null;
        $readOnly = false;
        $activeConversationId = $this->nullableString($request->query('conversation'));

        if ($activeConversationId !== null) {
            $ownsConversation = $approvals->conversations($membership)->where('id', $activeConversationId)->exists();
            $readOnly = ! $ownsConversation && $approvals->conversations($user)->where('id', $activeConversationId)->exists();

            if ($ownsConversation || $readOnly) {
                $pendingApproval = $ownsConversation ? $approvals->pending($activeConversationId) : null;
                $messages = DB::table('agent_conversation_messages')
                    ->where('conversation_id', $activeConversationId)
                    ->orderBy('created_at')
                    ->get(['id', 'role', 'content', 'created_at', 'steps', 'tool_calls', 'tool_results'])
                    ->map(fn (object $message) => [
                        'id' => $message->id,
                        'role' => $message->role,
                        'content' => $message->content,
                        'created_at' => $message->created_at,
                        'tool_calls' => $this->messageToolCalls($message),
                        'tool_results' => $this->messageToolResults($message),
                    ])
                    ->toArray();
            } else {
                $activeConversationId = null;
            }
        }

        $memberNames = $family->memberships()
            ->active()
            ->orderByRaw('LOWER(COALESCE(display_name, (SELECT name FROM users WHERE users.id = family_members.user_id)))')
            ->get()
            ->map(fn (FamilyMembership $membership): string => $membership->displayName())
            ->toArray();

        return Inertia::render('Ai/Chat', [
            'conversations' => $conversations->concat($history)->all(),
            'pendingApproval' => $pendingApproval,
            'readOnly' => $readOnly,
            'initialPrompt' => $request->query('prompt') === 'invite' ? 'Help me invite a family member.' : '',
            'messages' => $messages,
            'activeConversationId' => $activeConversationId,
            'memberNames' => $memberNames,
            'transcriptionAvailable' => $this->transcriptionProviders() !== [],
        ]);
    }

    /**
     * Transcribe uploaded audio to text using AI provider.
     */
    public function transcribe(TranscribeAudioRequest $request): JsonResponse
    {
        if (($quotaResponse = $this->quotaErrorResponse($this->authUser())) !== null) {
            return $quotaResponse;
        }

        $file = $request->file('audio');
        $audio = Base64Audio::fromUpload($file, $this->transcriptionAudioMimeType($file));
        $recordingMetadata = $this->transcriptionRecordingMetadata($request);

        $providers = $this->transcriptionProviders();

        if (
            $file->getSize() < self::MIN_TRANSCRIPTION_AUDIO_BYTES
            && (float) ($recordingMetadata['audio_level'] ?? 0.0) < self::MIN_TRANSCRIPTION_AUDIO_LEVEL
        ) {
            Log::warning('AI Transcription skipped because uploaded audio was too small', [
                ...$this->transcriptionLogContext($file, $audio, $recordingMetadata),
                'minimum_file_size' => self::MIN_TRANSCRIPTION_AUDIO_BYTES,
                'minimum_audio_level' => self::MIN_TRANSCRIPTION_AUDIO_LEVEL,
            ]);

            return response()->json([
                'message' => 'No microphone audio was captured. Check your microphone and try again.',
            ], 422);
        }

        $response = Transcription::of($audio)
            ->timeout(30)
            ->withProviderOptions(function (Provider $provider): array {
                if (! $provider instanceof OpenAiProvider || ! str_starts_with($provider->defaultTranscriptionModel(), 'gpt-transcribe')) {
                    return [];
                }

                return [
                    'prompt' => 'A voice message for FamilyFund, an app for tracking family contributions and expenses.',
                    'keywords[]' => 'FamilyFund',
                ];
            })
            ->generate($providers ?: null);
        $text = trim($response->text);
        $text = preg_replace('/\bFamily Fund\b/u', 'FamilyFund', $text) ?? $text;

        Log::info('AI Transcription completed', [
            'provider' => $response->meta->provider ?? null,
            'model' => $response->meta->model ?? null,
            ...$this->transcriptionLogContext($file, $audio, $recordingMetadata),
            'text_length' => mb_strlen($response->text),
            'usage' => $response->usage ?? null,
        ]);

        if ($text === '') {
            Log::warning('AI Transcription completed without recognized speech', [
                'provider' => $response->meta->provider ?? null,
                'model' => $response->meta->model ?? null,
                ...$this->transcriptionLogContext($file, $audio, $recordingMetadata),
                'usage' => $response->usage ?? null,
            ]);

            return response()->json([
                'message' => 'No speech was recognized. Check your microphone and try again.',
            ], 422);
        }

        return response()->json(['text' => $text])
            ->header('X-FamilyFunds-Transcription-Model', $response->meta->model ?? '');
    }

    /**
     * Get the configured transcription providers in failover order.
     *
     * @return array<int, Lab>
     */
    private function transcriptionProviders(): array
    {
        $providers = [
            Lab::OpenAI->value => Lab::OpenAI,
            Lab::Gemini->value => Lab::Gemini,
            Lab::Mistral->value => Lab::Mistral,
        ];

        $configuredProviders = array_filter(
            $providers,
            fn (Lab $provider): bool => ! empty(config("ai.providers.{$provider->value}.key"))
        );

        $defaultProviderValue = config('ai.default_for_transcription');
        $defaultProvider = is_string($defaultProviderValue) ? Lab::tryFrom($defaultProviderValue) : null;

        if ($defaultProvider instanceof Lab && array_key_exists($defaultProvider->value, $configuredProviders)) {
            $configuredProviders = [
                $defaultProvider->value => $defaultProvider,
            ] + array_diff_key($configuredProviders, [$defaultProvider->value => true]);
        }

        return array_values($configuredProviders);
    }

    private function transcriptionAudioMimeType(UploadedFile $file): string
    {
        $mimeType = Str::of($file->getClientMimeType() ?: $file->getMimeType() ?: '')
            ->before(';')
            ->trim()
            ->lower()
            ->toString();

        return match ($mimeType) {
            'audio/webm', 'video/webm' => 'audio/webm',
            'audio/mp4', 'audio/m4a', 'audio/x-m4a', 'video/mp4', 'application/mp4' => 'audio/mp4',
            'audio/mp3', 'audio/mpeg', 'audio/mpga' => 'audio/mpeg',
            'application/octet-stream', '' => $this->transcriptionAudioMimeTypeFromExtension($file),
            default => $mimeType,
        };
    }

    private function transcriptionAudioMimeTypeFromExtension(UploadedFile $file): string
    {
        $mimeTypes = [
            'webm' => 'audio/webm',
            'mp4' => 'audio/mp4',
            'm4a' => 'audio/mp4',
            'mp3' => 'audio/mpeg',
            'mpeg' => 'audio/mpeg',
            'mpga' => 'audio/mpeg',
            'ogg' => 'audio/ogg',
            'oga' => 'audio/ogg',
            'wav' => 'audio/wav',
            'wave' => 'audio/wav',
            'flac' => 'audio/flac',
        ];

        return $mimeTypes[Str::lower($file->getClientOriginalExtension())] ?? 'audio/webm';
    }

    /**
     * @return array{duration_seconds: float|null, audio_level: float|null, chunk_count: int|null, client_mime_type: string|null}
     */
    private function transcriptionRecordingMetadata(TranscribeAudioRequest $request): array
    {
        return [
            'duration_seconds' => $request->float('duration_seconds') ?: null,
            'audio_level' => $request->float('audio_level') ?: null,
            'chunk_count' => $request->integer('chunk_count') ?: null,
            'client_mime_type' => $request->string('client_mime_type')->toString() ?: null,
        ];
    }

    /**
     * @param  array{duration_seconds: float|null, audio_level: float|null, chunk_count: int|null, client_mime_type: string|null}  $recordingMetadata
     * @return array<string, mixed>
     */
    private function transcriptionLogContext(UploadedFile $file, Base64Audio $audio, array $recordingMetadata): array
    {
        return [
            'file_size' => $file->getSize(),
            'client_mime_type' => $file->getClientMimeType(),
            'detected_mime_type' => $file->getMimeType(),
            'provider_mime_type' => $audio->mimeType(),
            'recording' => $recordingMetadata,
        ];
    }

    /**
     * Stream an AI response for the given message.
     */
    public function stream(StreamAiChatRequest $request): HttpResponse
    {
        $originalMaximumExecutionTime = (int) ini_get('max_execution_time');

        set_time_limit(self::STREAM_MAX_EXECUTION_SECONDS);

        defer(static function () use ($originalMaximumExecutionTime): void {
            set_time_limit($originalMaximumExecutionTime);
        })->always();

        $validated = $request->validated();

        $user = $this->authUser();
        if (($quotaResponse = $this->quotaErrorResponse($user)) !== null) {
            return $quotaResponse;
        }
        $membership = $this->assistantMembership($user);
        $approvals = app(AiToolApprovals::class);
        $conversationId = $this->nullableString($validated['conversation_id'] ?? null);
        $decisions = $request->approvalDecisions();
        if ($decisions !== []) {
            abort_unless($conversationId !== null, 422);
            $resume = $approvals->decide($membership, $conversationId, $request->string('approval_message_id')->toString(), $decisions);

            $stream = (new FamilyAssistant($user, $resume['approved']))
                ->continue($conversationId, as: $membership)->stream($resume['decisions']);

            return $this->chatResponse($request, $stream, $conversationId);
        }

        $agent = new FamilyAssistant($user);
        $message = $this->stringValue($validated['message'] ?? null);
        if ($conversationId !== null && $approvals->conversations($membership)->where('id', $conversationId)->exists()) {
            $pending = $approvals->pending($conversationId);
            abort_if($pending !== null && ! $pending['expired'], 409, 'Review the proposed actions before continuing.');

            return $this->chatResponse($request, $agent->continue($conversationId, as: $membership)->stream($message), $conversationId);
        }

        return $this->chatResponse($request, $agent->forParticipant($membership)->stream($message));
    }

    private function chatResponse(Request $request, StreamableAgentResponse $stream, ?string $conversation = null): HttpResponse
    {
        $response = $stream->toResponse($request);
        $response->headers->set('X-Conversation-Id', $conversation ?? $stream->conversationId);

        return $response;
    }

    private function quotaErrorResponse(User $user): ?JsonResponse
    {
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        $quotaError = app(FamilyEntitlements::class)->aiQuotaError($family);

        return $quotaError !== null
            ? response()->json(['message' => $quotaError], 429)
            : null;
    }

    private function assistantMembership(User $user): FamilyMembership
    {
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return app(AiToolApprovals::class)->membership($user, $family);
    }

    private function personalConversations(User $user): Builder
    {
        $membership = $this->assistantMembership($user);

        return DB::table('agent_conversations')->where(function (Builder $query) use ($user, $membership): void {
            $query->where(fn (Builder $query) => $query->where('participant_type', $membership->getMorphClass())->where('participant_id', $membership->id))
                ->orWhere(fn (Builder $query) => $query->where('participant_type', $user->getMorphClass())->where('participant_id', $user->id));
        });
    }

    /**
     * Rename a conversation.
     */
    public function rename(RenameAiConversationRequest $request, string $conversation): RedirectResponse
    {
        $user = $this->authUser();

        $updated = app(AiToolApprovals::class)->conversations($this->assistantMembership($user))
            ->where('id', $conversation)
            ->update(['title' => $request->validated('title')]);

        if (! $updated) {
            abort(404);
        }

        return back();
    }

    /**
     * Delete a conversation and its messages.
     */
    public function destroy(string $conversation): RedirectResponse
    {
        $user = $this->authUser();

        DB::transaction(function () use ($conversation, $user) {
            $deleted = $this->personalConversations($user)
                ->where('id', $conversation)
                ->delete();

            if (! $deleted) {
                abort(404);
            }

            DB::table('agent_conversation_messages')
                ->where('conversation_id', $conversation)
                ->delete();
        });

        return back();
    }

    /**
     * @return array<string, mixed>|null
     */
    private function stringKeyedArray(mixed $value): ?array
    {
        if (! is_array($value)) {
            return null;
        }

        $items = [];

        foreach ($value as $key => $item) {
            if (is_string($key)) {
                $items[$key] = $item;
            }
        }

        return $items;
    }

    private function nullableString(mixed $value): ?string
    {
        return is_string($value) ? $value : null;
    }

    private function stringValue(mixed $value): string
    {
        return is_scalar($value) ? (string) $value : '';
    }
}
