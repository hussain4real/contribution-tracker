// Laravel's stream_end ends a reply even if the HTTP connection stays open.
export async function readAssistantStream(
    stream: ReadableStream<Uint8Array>,
    onEvent: (event: string, data: Record<string, unknown>) => void,
) {
    const reader = stream.getReader();
    const decoder = new TextDecoder();
    let buffer = '';
    try {
        while (true) {
            const { value, done } = await reader.read();
            buffer += decoder.decode(value, { stream: !done });
            if (done) buffer += '\n\n';
            const blocks = buffer.split(/\r?\n\r?\n/);
            buffer = blocks.pop() ?? '';
            for (const block of blocks) {
                let event = 'message';
                const lines: string[] = [];
                for (const line of block.split(/\r?\n/)) {
                    if (line.startsWith('event:')) event = line.slice(6).trim();
                    if (line.startsWith('data:')) lines.push(line.slice(5).trimStart());
                }
                const terminal = event === 'stream_end' || event === 'error';
                let data: unknown;
                if (lines.length) {
                    try {
                        data = JSON.parse(lines.join('\n'));
                    } catch {
                        // A malformed update should never keep the composer locked after a terminal event.
                    }
                }
                if (data && typeof data === 'object' && !Array.isArray(data)) {
                    onEvent(event, data as Record<string, unknown>);
                } else if (terminal) {
                    onEvent(event, {});
                }
                if (terminal) return;
            }
            if (done) return;
        }
    } finally {
        void reader.cancel().catch(() => {});
        reader.releaseLock();
    }
}
