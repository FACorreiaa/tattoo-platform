/**
 * No `navigator.sendBeacon`, as in an old browser. The test DOM's sends a real request to localhost, which fails
 * after the test that opened the page is over. A test about beacons puts its own in place, or mocks `beacon.ts`.
 */
function turnBeaconsOff(): void {
  Object.defineProperty(navigator, "sendBeacon", { configurable: true, value: undefined });
}

// A setup file (vite.config.ts): this runs before each test file.
turnBeaconsOff();

export { turnBeaconsOff };
