import assert from 'node:assert/strict';
import test from 'node:test';
import { readAssistantStream } from '../resources/js/lib/assistantStream.ts';

const encode = text => new TextEncoder().encode(text);

test('a terminal event unlocks a reply without waiting for the HTTP connection to close', { timeout: 1500 }, async () => {
    for (const terminal of ['stream_end', 'error']) {
        let cancelled = false;
        const stream = new ReadableStream({
            start(controller) {
                const frames = encode(': heartbeat\r\n\r\nevent: text_delta\r\ndata: {"delta":"₦45"}\r\n\r\n' +
                    'event: ' + terminal + '\r\ndata: {}\r\n\r\nevent: tool_call\r\ndata: {}\r\n\r\n');
                for (const byte of frames) controller.enqueue(Uint8Array.of(byte));
            },
            cancel() { cancelled = true; },
        });
        const events = [];
        await readAssistantStream(stream, (event, data) => events.push([event, data]));
        assert.deepEqual(events, [['text_delta',{delta:'₦45'}],[terminal,{}]]);
        assert.equal(cancelled, true);
        assert.equal(stream.locked, false);
    }
});

test('approval pauses and the last text survive split frames and a missing trailing newline', async () => {
    const stream = new ReadableStream({
        start(controller) {
            controller.enqueue(encode('event: tool_call\ndata: {}\n\nevent: tool_approval_request\ndata: {"pending_approvals":\n'));
            controller.enqueue(encode('data: [{"id":"sample"}]}\n\nevent: stream_end\ndata: {"text":"Review this action"}'));
            controller.close();
        },
    });
    const events = [];
    await readAssistantStream(stream, (event, data) => events.push([event, data]));
    assert.deepEqual(events, [['tool_call',{}], ['tool_approval_request',{pending_approvals:[{id:'sample'}]}], ['stream_end',{text:'Review this action'}]]);
});

test('cancelling a reply propagates the abort and releases the stream', async () => {
    const stream = new ReadableStream({
        start(controller) { controller.error(new DOMException('Stopped', 'AbortError')); },
    });
    await assert.rejects(readAssistantStream(stream,()=>{}), {name:'AbortError'});
    assert.equal(stream.locked, false);
});
