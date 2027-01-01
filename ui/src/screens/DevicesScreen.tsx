import { useEffect, useRef, useState, type Ref } from "react";
import type { Devices, DevicesState, Passkey } from "../core/devices";
import { passkeyWords } from "../core/passkeys";
import { waitInWords, type Refusal, type Session } from "../core/session";
import { dayOf, deviceName, momentWords, sinceWords } from "../core/words";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Dialog } from "../parts/Dialog";
import { PasswordField, TextField } from "../parts/Field";
import { Link, textLink } from "../parts/Link";
import { ListRow } from "../parts/ListRow";
import { Section } from "../parts/Section";
import { useFocusAfter } from "../parts/useFocusAfter";
import { useNow } from "../parts/useNow";
import { Page } from "./Shell";
import { problemWords } from "./StartScreen";

const longestName = 100;

interface DevicesScreenProps {
  state: DevicesState;
  devices: Devices;
  session: Session;
  titleRef: Ref<HTMLHeadingElement>;
}

export function refusalWords(refusal: Refusal): string {
  switch (refusal.problem) {
    case "wrong_password":
      return "That is not the password. Check it and try again.";
    case "too_many_attempts":
      return `There were 10 wrong passwords in 5 minutes. Try again in ${waitInWords(refusal.waitSeconds)}.`;
    case "password_too_short":
    case "password_too_long":
      return problemWords("invalid_request");
    case "failed":
    case "unreachable":
      return problemWords(refusal.problem);
    default:
      return passkeyWords(refusal.problem);
  }
}

export function DevicesScreen({
  state,
  devices,
  session,
  titleRef,
}: DevicesScreenProps) {
  const now = useNow();
  const { target: list, focus: focusList } = useFocusAfter<HTMLUListElement>();
  const [ending, setEnding] = useState<string>();
  const [problem, setProblem] = useState<string>();
  const [said, setSaid] = useState("");

  useEffect(() => {
    void devices.load();
  }, [devices]);

  const end = async (id: string, name: string, current: boolean) => {
    setEnding(id);
    const outcome = await (current ? session.signOut() : devices.end(id));
    setEnding(undefined);
    setProblem(outcome.ok ? undefined : refusalWords(outcome));
    if (outcome.ok && !current) {
      setSaid(`${name} is signed out.`);
      focusList();
    }
  };

  return (
    <Page>
      <div className="flex flex-col gap-2">
        <Link
          to="/settings"
          className={`${textLink} inline-flex min-h-control items-center self-start text-ui font-semibold`}
        >
          Back to Settings
        </Link>
        <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
          Signed-in devices
        </h1>
        <p className="max-w-prose text-body text-ink-muted">
          Every device signs out by itself 24 hours after it signed in, whether
          or not it was used.
        </p>
      </div>
      <output className="sr-only">{said}</output>
      {problem ? (
        <Banner headline="JamJar could not sign that device out.">
          {problem}
        </Banner>
      ) : null}
      {state.reading === "failed" ? (
        <>
          <Banner headline="JamJar could not read your devices.">
            Check that it is running, then try again.
          </Banner>
          <Button type="button" onPress={() => void devices.load()}>
            Try again
          </Button>
        </>
      ) : null}
      {state.reading === "reading" ? (
        <output className="text-body text-ink-muted">
          Reading your devices.
        </output>
      ) : null}
      {state.devices.length > 0 ? (
        <>
          <ul ref={list} tabIndex={-1} aria-label="Signed-in devices">
            {state.devices.map((device) => {
              const name = deviceName(device.user_agent);
              const used = sinceWords(new Date(device.last_used_at), now);
              return (
                <ListRow
                  key={device.id}
                  title={name}
                  tag={device.current ? "This device" : undefined}
                  lines={[
                    `Signed in ${momentWords(new Date(device.created_at), now)} · last used ${used}`,
                    `Signs out by itself ${momentWords(new Date(device.expires_at), now)}`,
                  ]}
                >
                  <Button
                    type="button"
                    kind="secondary"
                    busy={ending === device.id}
                    onPress={() => void end(device.id, name, device.current)}
                  >
                    {device.current ? (
                      "Sign out"
                    ) : (
                      <span>
                        End this session
                        <span className="sr-only"> on {name}</span>
                      </span>
                    )}
                  </Button>
                </ListRow>
              );
            })}
          </ul>
          <Passkeys
            state={state}
            devices={devices}
            onSaid={setSaid}
            now={now}
          />
        </>
      ) : null}
    </Page>
  );
}

interface PasskeysProps {
  state: DevicesState;
  devices: Devices;
  onSaid: (words: string) => void;
  now: Date;
}

function Passkeys({ state, devices, onSaid, now }: PasskeysProps) {
  const { target: section, focus } = useFocusAfter<HTMLElement>();
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<Passkey>();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  const remove = async (passkey: Passkey) => {
    setBusy(true);
    const outcome = await devices.removePasskey(passkey.id);
    setBusy(false);
    setRemoving(undefined);
    setProblem(outcome.ok ? undefined : refusalWords(outcome));
    if (outcome.ok) {
      onSaid(`The passkey ${passkey.name} is removed.`);
      focus();
    }
  };

  const usable = state.passkeysAvailable && devices.canAddPasskey();
  return (
    <Section title="Passkeys">
      <p className="max-w-prose text-body">
        Sign in with your fingerprint, face or a security key instead of typing
        the password.
      </p>
      {problem ? (
        <Banner headline="JamJar could not remove that passkey.">
          {problem}
        </Banner>
      ) : null}
      <section
        ref={section}
        tabIndex={-1}
        aria-label="Your passkeys"
        className="flex flex-col gap-5"
      >
        {state.passkeys.length > 0 ? (
          <ul>
            {state.passkeys.map((passkey) => (
              <ListRow
                key={passkey.id}
                title={passkey.name}
                lines={[
                  `Added ${dayOf(new Date(passkey.created_at), now)} · ${
                    passkey.last_used_at
                      ? `last used ${sinceWords(new Date(passkey.last_used_at), now)}`
                      : "not used yet"
                  }`,
                ]}
              >
                <Button
                  type="button"
                  kind="danger"
                  onPress={() => setRemoving(passkey)}
                >
                  <span>
                    Remove
                    <span className="sr-only"> the passkey {passkey.name}</span>
                  </span>
                </Button>
              </ListRow>
            ))}
          </ul>
        ) : null}
        {usable ? null : (
          <p className="max-w-prose text-body text-ink-muted">
            {state.passkeysAvailable
              ? "This browser can’t add a passkey. Open JamJar in another one to add it there."
              : "Passkeys need JamJar to be at an https address with a domain name, or at localhost. The README says how to change its address."}
          </p>
        )}
        {usable && adding ? (
          <PasskeyForm
            devices={devices}
            onLeft={(added) => {
              setAdding(false);
              onSaid(added ? `The passkey ${added} is added.` : "");
              focus();
            }}
          />
        ) : null}
        {usable && !adding ? (
          <div className="flex">
            <Button
              type="button"
              kind="secondary"
              onPress={() => setAdding(true)}
            >
              Add a passkey
            </Button>
          </div>
        ) : null}
      </section>
      {removing ? (
        <Dialog
          title={`Remove ${removing.name}?`}
          keep="Keep it"
          remove="Remove this passkey"
          busy={busy}
          onKeep={() => setRemoving(undefined)}
          onRemove={() => void remove(removing)}
        >
          It can’t sign you in after this. Devices that are signed in now stay
          signed in.
        </Dialog>
      ) : null}
    </Section>
  );
}

interface PasskeyFormProps {
  devices: Devices;
  onLeft: (added?: string) => void;
}

function PasskeyForm({ devices, onLeft }: PasskeyFormProps) {
  const [name, setName] = useState(() => deviceName(navigator.userAgent));
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [nameError, setNameError] = useState<string>();
  const [passwordError, setPasswordError] = useState<string>();
  const [problem, setProblem] = useState<string>();
  const nameInput = useRef<HTMLInputElement>(null);
  const passwordInput = useRef<HTMLInputElement>(null);

  useEffect(() => nameInput.current?.focus(), []);

  const add = async () => {
    const chosen = name.trim();
    const length = [...chosen].length;
    const badName =
      length === 0
        ? "Type a name first."
        : length > longestName
          ? `That name has ${length} characters. It can have at most ${longestName}.`
          : undefined;
    const noPassword =
      password === "" ? "Type your password first." : undefined;
    setNameError(badName);
    setPasswordError(noPassword);
    setProblem(undefined);
    if (badName) {
      nameInput.current?.focus();
      return;
    }
    if (noPassword) {
      passwordInput.current?.focus();
      return;
    }
    setBusy(true);
    const outcome = await devices.addPasskey(chosen, password);
    setBusy(false);
    if (outcome.ok) {
      onLeft(chosen);
      return;
    }
    if (
      outcome.problem === "wrong_password" ||
      outcome.problem === "too_many_attempts"
    ) {
      setPasswordError(refusalWords(outcome));
      passwordInput.current?.focus();
      return;
    }
    setProblem(refusalWords(outcome));
  };

  return (
    <form
      noValidate
      className="flex flex-col gap-5"
      onSubmit={(event) => {
        event.preventDefault();
        void add();
      }}
    >
      {problem ? (
        <Banner headline="No passkey was added.">{problem}</Banner>
      ) : null}
      <TextField
        label="Name of this passkey"
        hint="So you can tell your passkeys apart."
        value={name}
        error={nameError}
        inputRef={nameInput}
        onChange={setName}
      />
      <PasswordField
        label="Current password"
        purpose="current-password"
        value={password}
        error={passwordError}
        inputRef={passwordInput}
        onChange={setPassword}
      />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" kind="secondary" busy={busy}>
          Add this passkey
        </Button>
        <Button
          type="button"
          kind="quiet"
          unavailable={busy}
          onPress={() => onLeft()}
        >
          Don’t add one
        </Button>
      </div>
    </form>
  );
}
