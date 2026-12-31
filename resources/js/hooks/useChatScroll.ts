import { useCallback, useLayoutEffect, useRef, useState } from 'react';

export function useChatScroll(hasMessages: boolean) {
    const panel = useRef<HTMLDivElement>(null);
    const content = useRef<HTMLDivElement>(null);
    const approval = useRef<HTMLDivElement>(null);
    const following = useRef(true);
    const lastPinnedTop = useRef<number | null>(null);
    const [showJump, setShowJump] = useState(false);

    const follow = useCallback(() => {
        const view = panel.current;
        if (!view?.clientHeight || !following.current) return;
        view.scrollTop = approval.current?.offsetTop ?? view.scrollHeight;
        lastPinnedTop.current = view.scrollTop;
    }, []);

    const jumpToLatest = useCallback(() => {
        following.current = true;
        setShowJump(false);
        follow();
    }, [follow]);

    const trackPosition = () => {
        const view = panel.current;
        // A scroll event from the last update can arrive after more text has streamed in.
        if (!view?.clientHeight || !hasMessages || view.scrollTop === lastPinnedTop.current) return;
        lastPinnedTop.current = null;
        following.current = view.scrollHeight - view.clientHeight - view.scrollTop <= 32;
        setShowJump(!following.current);
    };

    useLayoutEffect(() => {
        const view = panel.current;
        const thread = content.current;
        if (!view || !thread || !hasMessages) return;

        // Follow streaming replies and keyboard resizes only while the reader is at the end.
        follow();
        const observer = new ResizeObserver(follow);
        observer.observe(view);
        observer.observe(thread);
        return () => observer.disconnect();
    }, [follow, hasMessages]);

    return { panel, content, approval, trackPosition, showJump, jumpToLatest };
}
