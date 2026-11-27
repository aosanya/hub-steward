import { useEffect, useRef, useState } from "react";

export type Loaded<T> = { state: "loading" } | { state: "error" } | { state: "ready"; data: T };

export function useLoad<T>(load: () => Promise<T>, key: string, refreshMs?: number, scope?: string): Loaded<T> {
  const [result, setResult] = useState<Loaded<T>>({ state: "loading" });
  const lastScope = useRef<string | undefined>(undefined);
  useEffect(() => {
    let live = true;
    const keepRows = scope !== undefined && lastScope.current === scope;
    lastScope.current = scope;
    const kept = (now: Loaded<T>, next: Loaded<T>) => (keepRows && now.state === "ready" ? now : next);
    setResult((now) => kept(now, { state: "loading" }));
    load().then(
      (data) => live && setResult({ state: "ready", data }),
      () => live && setResult((now) => kept(now, { state: "error" })),
    );
    const timer = refreshMs
      ? setInterval(() => {
          if (document.hidden) return;
          load().then(
            (data) => live && setResult({ state: "ready", data }),
            () => undefined,
          );
        }, refreshMs)
      : undefined;
    return () => {
      live = false;
      if (timer) clearInterval(timer);
    };
  }, [key, refreshMs]);
  return result;
}
