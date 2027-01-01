import { useCallback, useEffect, useRef, useState } from "react";

export function useFocusAfter<Target extends HTMLElement>() {
  const target = useRef<Target>(null);
  const [asked, setAsked] = useState(0);
  useEffect(() => {
    if (asked > 0) {
      target.current?.focus();
    }
  }, [asked]);
  const focus = useCallback(() => setAsked((count) => count + 1), []);
  return { target, focus };
}
