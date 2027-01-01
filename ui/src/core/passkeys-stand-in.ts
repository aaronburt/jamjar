import type { PasskeyBrowser } from "./passkeys";

const unasked = () =>
  Promise.reject(new Error("The test did not expect to use a passkey."));

export const noPasskeys: PasskeyBrowser = {
  supported: () => false,
  create: unasked,
  use: unasked,
};
