import type { PasskeyBrowser } from "./passkeys";

function answerOf(credential: Credential | null): unknown {
  if (!(credential instanceof PublicKeyCredential)) {
    throw new Error("The browser gave something other than a passkey.");
  }
  return credential.toJSON();
}

export const browserPasskeys: PasskeyBrowser = {
  supported: () =>
    typeof PublicKeyCredential === "function" &&
    "parseCreationOptionsFromJSON" in PublicKeyCredential,
  create: async (options) =>
    answerOf(
      await navigator.credentials.create({
        publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(
          options as PublicKeyCredentialCreationOptionsJSON,
        ),
      }),
    ),
  use: async (options) =>
    answerOf(
      await navigator.credentials.get({
        publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(
          options as PublicKeyCredentialRequestOptionsJSON,
        ),
      }),
    ),
};
