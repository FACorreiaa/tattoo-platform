import { useEffect, useState } from "react";

/** `value`, once it has stopped changing for `delayMs`. Starts at the first value, with no delay. */
function useDebouncedValue<Value>(value: Value, delayMs: number): Value {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => {
      setSettled(value);
    }, delayMs);
    return () => {
      clearTimeout(timer);
    };
  }, [value, delayMs]);
  return settled;
}

export { useDebouncedValue };
