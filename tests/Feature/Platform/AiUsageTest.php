<?php

declare(strict_types=1);

use App\Ai\Agents\FamilyAssistant;
use App\Ai\Tools\GetFundBalance;
use App\Features\AiAssistant;
use App\Filament\Pages\AiUsage as UsagePage;
use App\Models\Family;
use App\Models\User;
use App\Services\AiUsage;
use App\Services\ModelsDevPricing;
use Illuminate\Http\Client\Factory;
use Illuminate\Http\Client\Request as ClientRequest;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Defer\DeferredCallbackCollection;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Event;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use Laravel\Ai\Ai;
use Laravel\Ai\Events\StepFailed;
use Laravel\Ai\Events\ToolFailed;
use Laravel\Ai\Files\Base64Audio;
use Laravel\Ai\Gateway\FakeTextGateway;
use Laravel\Ai\Responses\Data\Meta;
use Laravel\Ai\Responses\Data\TextUsage;
use Laravel\Ai\Responses\Data\ToolCall;
use Laravel\Ai\Responses\Data\TranscriptionSegment;
use Laravel\Ai\Responses\Data\TranscriptionUsage;
use Laravel\Ai\Responses\TextResponse;
use Laravel\Ai\Responses\TranscriptionResponse;
use Laravel\Ai\Transcription;
use Laravel\Pennant\Feature;
use Livewire\Livewire;

use function Laravel\Ai\agent;

beforeEach(function () {
    config(['cache.stores.file.driver' => 'array']);
    Http::preventStrayRequests();
});

it('records streamed model steps and nested tools once without keeping their content', function () {
    Http::fake([ModelsDevPricing::URL => Http::response([
        'openai' => ['models' => ['gpt-6.1-terra' => ['cost' => [
            'input' => 1, 'output' => 4, 'cache_read' => 0.1, 'cache_write' => 1.25, 'reasoning' => 2,
        ]]]],
    ])]);
    $family = Family::factory()->create();
    $user = User::factory()->admin()->create(['family_id' => $family->id]);
    Feature::for($user)->activate(AiAssistant::class);

    $model = 'gpt-6.1-terra';
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('delegate_balance', 'fund_balance', ['task' => 'private sub-agent input']),
        new ToolCall('read_balance', 'GetFundBalance', []),
        new TextResponse('private specialist response', new TextUsage(50, 10), new Meta('openai', $model)),
        new TextResponse('private final response', new TextUsage(100, 15, 20, 10, 5), new Meta('openai', $model)),
    ]));

    $response = $this->actingAs($user)
        ->postJson(route('ai.chat', ['current_family' => $family->slug]), ['message' => 'private user prompt'])
        ->assertSuccessful();

    expect($response->streamedContent())->toContain('"type":"stream_end"');
    $rows = DB::table('ai_usage_events')->where('family_id', $family->id)->where('user_id', $user->id)->get();
    expect($rows->where('kind', 'model'))->toHaveCount(4)
        ->and($rows->where('kind', 'tool')->pluck('tool')->sort()->values()->all())->toBe(['GetFundBalance', 'fund_balance'])
        ->and($rows->sum('input_tokens'))->toBe(150)
        ->and($rows->sum('output_tokens'))->toBe(25)
        ->and($rows->sum('estimated_nano_usd'))->toBe(224_500)
        ->and($rows->toJson())->not->toContain('private');
    Http::assertSentCount(1);
});

it('prices model aliases, context tiers and audio tokens using Models.dev', function () {
    Http::fake([ModelsDevPricing::URL => Http::response([
        'google' => ['models' => ['gemini-test' => ['cost' => [
            'input' => 1, 'output' => 3, 'input_audio' => 2,
            'tiers' => [null, ['input' => 2, 'output' => 5, 'tier' => ['type' => 'context', 'size' => 120]]],
        ]]]],
        'openai' => ['models' => [
            'free-test' => ['cost' => ['input' => 0, 'output' => 0]],
            'no-output-rate' => ['cost' => ['input' => 0]],
            'legacy-tier' => ['cost' => ['input' => 1, 'output' => 2, 'context_over_200k' => ['input' => 2]]],
        ]],
    ])]);
    $pricing = app(ModelsDevPricing::class);

    expect($pricing->estimateNanoUsd('gemini', 'models/gemini-test', 'gemini-test', new TextUsage(121, 4)))->toBe(262_000)
        ->and($pricing->estimateNanoUsd('gemini', 'gemini-test-2026-11-15', 'gemini-test', new TranscriptionUsage(30, 5, audioSeconds: 4.5)))->toBe(75_000)
        ->and($pricing->estimateNanoUsd('openai', 'free-test', 'free-test', new TextUsage(1, 1)))->toBe(0)
        ->and($pricing->estimateNanoUsd('openai', 'no-output-rate', 'no-output-rate', new TextUsage(1, 1)))->toBeNull()
        ->and($pricing->estimateNanoUsd('openai', 'legacy-tier', 'legacy-tier', new TextUsage(200_001, 0)))->toBe(400_002_000)
        ->and($pricing->estimateNanoUsd('openai', 'unknown', 'unknown', new TextUsage(1, 1)))->toBeNull()
        ->and($pricing->estimateNanoUsd('gemini', 'gemini-test', 'gemini-test', new TranscriptionUsage(audioSeconds: 4.5)))->toBeNull();
    Http::assertSentCount(1);
});

it('uses the saved catalog across requests and leaves calls unpriced when the endpoint cannot connect', function () {
    Cache::store('file')->put('ai-usage:models-dev:v1', ['openai' => ['catalog-test' => ['input' => 1, 'output' => 1]]], 3600);
    Http::fake([ModelsDevPricing::URL => Http::failedConnection()]);
    $usage = new TextUsage(1, 1);

    expect((new ModelsDevPricing)->estimateNanoUsd('openai', 'catalog-test', 'catalog-test', $usage))->toBe(2000);
    Http::assertNothingSent();
    Cache::store('file')->forget('ai-usage:models-dev:v1');
    expect((new ModelsDevPricing)->estimateNanoUsd('openai', 'catalog-test', 'catalog-test', $usage))->toBeNull();
});

it('retains usage when Models.dev pricing is unavailable', function () {
    Http::fake([ModelsDevPricing::URL => Http::response([], 503)]);
    $family = Family::factory()->create();
    $user = User::factory()->admin()->create(['family_id' => $family->id]);
    Feature::for($user)->activate(AiAssistant::class);
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new TextResponse('Try again soon', new TextUsage(11, 7), new Meta('openai', 'unknown')),
    ]));

    $this->actingAs($user)
        ->postJson(route('ai.chat', ['current_family' => $family->slug]), ['message' => 'How much is due?'])
        ->assertSuccessful()
        ->streamedContent();

    $this->assertDatabaseHas('ai_usage_events', [
        'user_id' => $user->id, 'family_id' => $family->id, 'input_tokens' => 11,
        'output_tokens' => 7, 'estimated_nano_usd' => null,
    ]);
});

it('attributes voice transcription to its user and family without storing the transcript', function () {
    Http::fake([ModelsDevPricing::URL => Http::response([
        'google' => ['models' => ['gemini-3.5-flash' => ['cost' => ['input' => 1, 'output' => 5, 'input_audio' => 2]]]],
    ])]);
    config(['ai.default_for_transcription' => 'gemini', 'ai.providers.gemini.key' => 'gemini-test']);
    $family = Family::factory()->create();
    $user = User::factory()->member()->create(['family_id' => $family->id]);
    Feature::for($user)->activate(AiAssistant::class);
    Transcription::fake([new TranscriptionResponse(
        'private transcript', collect([new TranscriptionSegment('private transcript', 'Speaker 1', 0.0, 4.5)]),
        new TranscriptionUsage(100, 10, audioSeconds: 4.5), new Meta('gemini', 'gemini-3.5-flash'),
    )]);

    $this->actingAs($user)->postJson(route('ai.transcribe', ['current_family' => $family->slug]), [
        'audio' => UploadedFile::fake()->createWithContent('recording.webm', str_repeat('audio', 20_480))->mimeType('audio/webm'),
    ])->assertSuccessful()->assertJsonPath('text', 'private transcript');

    $this->assertDatabaseHas('ai_usage_events', [
        'user_id' => $user->id, 'family_id' => $family->id, 'kind' => 'transcription',
        'provider' => 'gemini', 'model' => 'gemini-3.5-flash', 'audio_milliseconds' => 4500,
        'input_tokens' => 100, 'output_tokens' => 10, 'estimated_nano_usd' => 250_000,
    ]);
    expect(DB::table('ai_usage_events')->get()->toJson())->not->toContain('private transcript');
});

it('ignores unattributed activity and counts failed family model and tool attempts', function () {
    config(['ai.providers.openai.key' => 'openai-test']);
    Transcription::fake(['Unattributed']);
    Transcription::of(new Base64Audio(base64_encode('demo'), 'audio/webm'))->generate('openai');
    $provider = Ai::textProvider('openai');
    $exception = new RuntimeException('private exception text');
    Event::dispatch(new StepFailed('anonymous', 1, agent('Helper'), $provider, 'example', true, $exception, 10.0));
    $this->assertDatabaseCount('ai_usage_events', 0);

    $user = User::factory()->admin()->create();
    $assistant = new FamilyAssistant($user);
    Event::dispatch(new StepFailed('user-attempt', 1, $assistant, $provider, 'example', true, $exception, 19.0));
    Event::dispatch(new ToolFailed('user-attempt', 'tool-id', $assistant, new GetFundBalance($user), [], $exception, 5.0));
    $this->assertDatabaseHas('ai_usage_events', ['user_id' => $user->id, 'kind' => 'model', 'failed' => 1, 'latency_milliseconds' => 19]);
    $this->assertDatabaseHas('ai_usage_events', ['user_id' => $user->id, 'kind' => 'tool', 'failed' => 1, 'latency_milliseconds' => 5]);
    expect(DB::table('ai_usage_events')->get()->toJson())->not->toContain('private exception text');

    Log::shouldReceive('warning')->once()->with('Could not record AI usage', ['exception' => RuntimeException::class]);
    $database = DB::getFacadeRoot();
    DB::shouldReceive('table')->with('ai_usage_events')->once()->andThrow(new RuntimeException('unavailable'));
    Event::dispatch(new StepFailed('unavailable', 1, $assistant, $provider, 'example', true, $exception, 19.0));
    DB::swap($database);
});

it('writes Cloudflare usage in a separate batch after the response', function () {
    require_once __DIR__.'/../../../deployment/d1-proof/autoload.php';
    $database = 'familyfunds-d1-web-staging';
    $url = 'https://familyfunds-d1-staging-sql.familyfunds-lab.workers.dev';
    config([
        'd1-staging.enabled' => true,
        'd1-staging.database' => $database,
        'd1-staging.url' => $url,
        'd1-staging.token' => 'staging-test-token',
    ]);
    Http::fake([$url.'/batch' => Http::response(['database' => $database, 'result' => []])]);
    $service = app(AiUsage::class);
    foreach (['first', 'second'] as $id) {
        $service->record([
            'id' => hash('sha256', $id), 'occurred_at' => now('UTC')->toDateTimeString(), 'kind' => 'tool', 'tool' => 'GetFundBalance',
        ]);
    }

    Http::assertNothingSent();
    app(DeferredCallbackCollection::class)->invoke();
    Http::assertSentCount(1);
    Http::assertSent(function (ClientRequest $request) use ($url): bool {
        $sql = data_get($request->data(), 'batch.0.sql');

        return $request->url() === $url.'/batch' && is_string($sql)
            && str_starts_with($sql, 'insert or ignore into "ai_usage_events"')
            && data_get($request->data(), 'batch.1.params.3') === 'GetFundBalance';
    });
    $this->assertDatabaseCount('ai_usage_events', 0);

    Http::swap(new Factory);
    Http::preventStrayRequests();
    Http::fake([
        $url.'/query' => Http::response(['database' => $database, 'result' => ['results' => []]]),
        $url.'/batch' => Http::response([], 503),
    ]);
    $since = now('UTC')->subWeek()->toDateTimeString();
    $report = $service->report($since, 11, 28, 'tool', 1);
    expect($report['groups'])->toBe([]);
    Http::assertSent(fn (ClientRequest $request): bool => $request->url() === $url.'/query'
        && data_get($request->data(), 'params') === [$since, 11, 28, 'tool']);

    Log::shouldReceive('warning')->once()->with('Could not save AI usage batch', ['exception' => RuntimeException::class, 'events' => 1]);
    $service->record(['id' => hash('sha256', 'retry'), 'occurred_at' => now('UTC')->toDateTimeString(), 'kind' => 'tool']);
    app(DeferredCallbackCollection::class)->invoke();
});

it('restricts the usage dashboard to platform super admins', function () {
    $url = UsagePage::getUrl();
    $this->get($url)->assertRedirect();
    $this->actingAs(User::factory()->admin()->create())->get($url)->assertForbidden();
    $this->actingAs(User::factory()->admin()->superAdmin()->create())
        ->get($url)->assertSuccessful()->assertSee('AI Usage')->assertSee('No usage in this period.');
});

it('breaks down usage by family, user, model and tool with a shared filter', function () {
    $family = Family::factory()->create(['name' => 'Acacia House']);
    $otherFamily = Family::factory()->create(['name' => 'Juniper House']);
    $member = User::factory()->member()->create(['name' => 'Usage Member', 'family_id' => $family->id]);
    $otherMember = User::factory()->member()->create(['name' => 'Other Member', 'family_id' => $otherFamily->id]);
    $service = app(AiUsage::class);
    $modelEvent = [
        'id' => hash('sha256', 'model-test'),
        'occurred_at' => now('UTC')->subDays(2)->toDateTimeString(),
        'user_id' => $member->id,
        'family_id' => $family->id,
        'kind' => 'model',
        'provider' => 'gemini',
        'model' => 'gemini-3.5-flash',
        'input_tokens' => 1200,
        'estimated_nano_usd' => 4_500_000,
    ];
    $service->record($modelEvent);
    $service->record($modelEvent);
    $service->record([
        'id' => hash('sha256', 'tool-test'),
        'occurred_at' => $modelEvent['occurred_at'],
        'user_id' => $member->id,
        'family_id' => $family->id,
        'kind' => 'tool',
        'tool' => 'GetFundBalance',
        'failed' => 1,
        'latency_milliseconds' => 16,
    ]);
    $service->record([
        ...$modelEvent,
        'id' => hash('sha256', 'other-model-test'),
        'occurred_at' => now('UTC')->subDays(12)->toDateTimeString(),
        'user_id' => $otherMember->id,
        'family_id' => $otherFamily->id,
    ]);

    $this->actingAs(User::factory()->admin()->superAdmin()->create());
    Livewire::test(UsagePage::class)
        ->assertSee('Acacia House')->assertSee('Juniper House')
        ->set('breakdown', 'invalid')->assertSee('Acacia House')
        ->set('days', 7)->assertDontSee('Juniper House')->assertSee('1,200')
        ->call('filterFamily', $family->id)->assertSee('Usage Member')->assertDontSee('Other Member')
        ->call('filterUser', $member->id)->assertSee('Usage Member')->assertSee('Acacia House')
        ->call('changePage', 1)->assertSee('Page 2')
        ->call('changePage', -1)->assertSee('Acacia House')
        ->call('showBreakdown', 'model')->assertSee('gemini / gemini-3.5-flash')->assertSee('$0.004500')
        ->call('showBreakdown', 'tool')->assertSee('Recent tool executions')->assertSee('GetFundBalance')
        ->assertSee('Failed')->assertSee('16 ms');
});
