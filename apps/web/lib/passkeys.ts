// Browser side of passkeys (docs/adr/0022-passkeys.md): turns the API's
// JSON WebAuthn options into what navigator.credentials expects, and the
// resulting credential back into JSON. Base64url is converted by hand so
// no WebAuthn helper package is needed.
import { api, type LoginResult, type Passkey, type PasskeyCredentialJSON, type PasskeyOptionsJSON } from "./api";

export function passkeysSupported(): boolean {
  return typeof window !== "undefined" && typeof window.PublicKeyCredential === "function";
}

export function base64urlToBuffer(s: string): ArrayBuffer {
  const b64 = s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4);
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

export function bufferToBase64url(buf: ArrayBuffer | ArrayBufferView): string {
  const bytes = buf instanceof ArrayBuffer ? new Uint8Array(buf) : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
  let bin = "";
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

type Descriptor = { id: string; type: string; transports?: string[] };

function descriptors(list: unknown): PublicKeyCredentialDescriptor[] | undefined {
  if (!Array.isArray(list)) return undefined;
  return (list as Descriptor[]).map((d): PublicKeyCredentialDescriptor => ({
    type: "public-key",
    id: base64urlToBuffer(d.id),
    ...(d.transports ? { transports: d.transports as AuthenticatorTransport[] } : {}),
  }));
}

function creationOptions(opts: PasskeyOptionsJSON): PublicKeyCredentialCreationOptions {
  const pk = opts.publicKey as Record<string, unknown> & { challenge: string; user: { id: string; name: string; displayName: string } };
  return {
    ...(pk as unknown as PublicKeyCredentialCreationOptions),
    challenge: base64urlToBuffer(pk.challenge),
    user: { ...pk.user, id: base64urlToBuffer(pk.user.id) },
    excludeCredentials: descriptors(pk.excludeCredentials),
  };
}

function requestOptions(opts: PasskeyOptionsJSON): PublicKeyCredentialRequestOptions {
  const pk = opts.publicKey as Record<string, unknown> & { challenge: string };
  return {
    ...(pk as unknown as PublicKeyCredentialRequestOptions),
    challenge: base64urlToBuffer(pk.challenge),
    allowCredentials: descriptors(pk.allowCredentials),
  };
}

function credentialJSON(cred: PublicKeyCredential): PasskeyCredentialJSON {
  const r = cred.response;
  const response: Record<string, unknown> = { clientDataJSON: bufferToBase64url(r.clientDataJSON) };
  if ("attestationObject" in r) {
    const att = r as AuthenticatorAttestationResponse;
    response.attestationObject = bufferToBase64url(att.attestationObject);
    response.transports = typeof att.getTransports === "function" ? att.getTransports() : [];
  } else {
    const assertion = r as AuthenticatorAssertionResponse;
    response.authenticatorData = bufferToBase64url(assertion.authenticatorData);
    response.signature = bufferToBase64url(assertion.signature);
    response.userHandle = assertion.userHandle ? bufferToBase64url(assertion.userHandle) : null;
  }
  return {
    id: cred.id,
    rawId: bufferToBase64url(cred.rawId),
    type: cred.type,
    authenticatorAttachment: cred.authenticatorAttachment ?? null,
    clientExtensionResults: cred.getClientExtensionResults() as unknown as Record<string, unknown>,
    response,
  };
}

/** True when the person closed or refused the browser's passkey prompt. */
export function passkeyCancelled(err: unknown): boolean {
  return err instanceof DOMException && (err.name === "NotAllowedError" || err.name === "AbortError");
}

/**
 * Creates a passkey on this device and saves it under name. The current
 * password is asked for first, so a stolen session can't add a passkey.
 */
export async function registerPasskey(name: string, currentPassword: string): Promise<Passkey> {
  const opts = await api.passkeyRegisterBegin(currentPassword);
  const cred = (await navigator.credentials.create({ publicKey: creationOptions(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new DOMException("No passkey was created.", "NotAllowedError");
  return api.passkeyRegisterFinish(name, credentialJSON(cred));
}

/** Signs in with any passkey for this site; the browser asks which. */
export async function signInWithPasskey(): Promise<LoginResult> {
  const opts = await api.passkeyLoginBegin();
  const cred = (await navigator.credentials.get({ publicKey: requestOptions(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new DOMException("No passkey was chosen.", "NotAllowedError");
  return api.passkeyLoginFinish(credentialJSON(cred));
}
