import {
  DesktopIcon,
  DeviceMobileIcon,
  FingerprintIcon,
  LockIcon,
  SignOutIcon,
  TrashIcon,
} from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import type { Devices, DevicesState, Passkey } from "../core/devices";
import type { Settings, SettingsChange } from "../core/jobs";
import { passkeyWords } from "../core/passkeys";
import {
  passwordLengthProblem,
  waitInWords,
  type Refusal,
  type Session,
} from "../core/session";
import { dayOf, deviceName, momentWords, sinceWords } from "../core/words";
import { AddButton } from "../parts/AddButton";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Dialog } from "../parts/Dialog";
import { PasswordField, TextField } from "../parts/Field";
import { Fold } from "../parts/Fold";
import { IconButton } from "../parts/IconButton";
import { ListRow } from "../parts/ListRow";
import { NumberRow } from "../parts/NumberRow";
import { Rows } from "../parts/Rows";
import { Section } from "../parts/Section";
import { useFocusAfter } from "../parts/useFocusAfter";
import { useNow } from "../parts/useNow";
import { Well } from "../parts/Well";
import { tooLong, tooShort } from "./PasswordScreen";
import { problemWords } from "./StartScreen";

const longestName = 100;

export function refusalWords(refusal: Refusal): string {
  switch (refusal.problem) {
    case "wrong_password":
      return "That is not the password. Check it and try again.";
    case "too_many_attempts":
      return `There were too many wrong passwords. Try again in ${waitInWords(refusal.waitSeconds)}.`;
    case "password_too_short":
      return "That password is too short. Choose a longer one.";
    case "password_too_long":
      return "That password is too long. Choose a shorter one.";
    case "failed":
    case "unreachable":
      return problemWords(refusal.problem);
    default:
      return passkeyWords(refusal.problem);
  }
}

interface SignInSectionProps {
  settings: Settings;
  onSave: (change: SettingsChange) => Promise<string | undefined>;
  state: DevicesState;
  devices: Devices;
  session: Session;
  onDone: (words: string) => void;
}

export function SignInSection({
  settings,
  onSave,
  state,
  devices,
  session,
  onDone,
}: SignInSectionProps) {
  const now = useNow();
  const number = { settings, onSave };

  useEffect(() => {
    void devices.load();
  }, [devices]);

  return (
    <>
      <Password
        session={session}
        shortest={settings.numbers.shortest_password.value}
        onChanged={() => {
          onDone("Your password is changed.");
          void devices.load();
        }}
      />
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
          <Passkeys state={state} devices={devices} onDone={onDone} now={now} />
          <SignedInDevices
            state={state}
            devices={devices}
            session={session}
            onDone={onDone}
            now={now}
          />
        </>
      ) : null}
      <Fold name="More">
        <Rows label="More sign-in settings">
          <NumberRow
            {...number}
            setting="session_hours"
            label="Stay signed in for"
            unit="hours"
          />
          <NumberRow
            {...number}
            setting="wrong_passwords"
            label="Wrong passwords before a wait"
          />
          <NumberRow
            {...number}
            setting="password_wait_minutes"
            label="Length of the wait"
            unit="minutes"
          />
          <NumberRow
            {...number}
            setting="shortest_password"
            label="Shortest password"
            unit="characters"
          />
        </Rows>
      </Fold>
    </>
  );
}

interface PasswordProps {
  session: Session;
  shortest: number;
  onChanged: () => void;
}

function Password({ session, shortest, onChanged }: PasswordProps) {
  const [changing, setChanging] = useState(false);
  const { target: row, focus } = useFocusAfter<HTMLUListElement>();

  const close = () => {
    setChanging(false);
    focus();
  };

  return (
    <>
      <Rows label="Password" listRef={row}>
        <ListRow title="Password" icon={LockIcon}>
          {changing ? null : (
            <Button
              type="button"
              kind="secondary"
              onPress={() => setChanging(true)}
            >
              <span>
                Change<span className="sr-only"> your password</span>
              </span>
            </Button>
          )}
        </ListRow>
      </Rows>
      {changing ? (
        <Well>
          <PasswordForm
            session={session}
            shortest={shortest}
            onCancel={close}
            onChanged={() => {
              close();
              onChanged();
            }}
          />
        </Well>
      ) : null}
    </>
  );
}

interface PasswordFormProps {
  session: Session;
  shortest: number;
  onCancel: () => void;
  onChanged: () => void;
}

function PasswordForm({
  session,
  shortest,
  onCancel,
  onChanged,
}: PasswordFormProps) {
  const [current, setCurrent] = useState("");
  const [chosen, setChosen] = useState("");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<{
    at: "current" | "chosen" | "form";
    words: string;
  }>();
  const currentInput = useRef<HTMLInputElement>(null);
  const chosenInput = useRef<HTMLInputElement>(null);

  useEffect(() => currentInput.current?.focus(), []);

  const refuse = (at: "current" | "chosen" | "form", words: string) => {
    setRefusal({ at, words });
    (at === "chosen" ? chosenInput : currentInput).current?.focus();
  };

  const change = async () => {
    setRefusal(undefined);
    if (current === "") {
      refuse("current", "Type your password first.");
      return;
    }
    const length = passwordLengthProblem(chosen, shortest);
    if (length) {
      refuse(
        "chosen",
        length.problem === "password_too_short"
          ? tooShort(chosen, shortest)
          : tooLong(chosen),
      );
      return;
    }
    setBusy(true);
    const outcome = await session.changePassword(current, chosen);
    setBusy(false);
    if (outcome.ok) {
      onChanged();
      return;
    }
    const aboutCurrent =
      outcome.problem === "wrong_password" ||
      outcome.problem === "too_many_attempts";
    refuse(aboutCurrent ? "current" : "form", refusalWords(outcome));
  };

  const errorAt = (at: "current" | "chosen") =>
    refusal?.at === at ? refusal.words : undefined;
  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        void change();
      }}
    >
      {refusal?.at === "form" ? (
        <Banner headline="Your password was not changed.">
          {refusal.words}
        </Banner>
      ) : null}
      <PasswordField
        label="Current password"
        purpose="current-password"
        value={current}
        error={errorAt("current")}
        inputRef={currentInput}
        onChange={setCurrent}
      />
      <PasswordField
        label="New password"
        purpose="new-password"
        hint="Saving it signs out your other devices."
        value={chosen}
        error={errorAt("chosen")}
        inputRef={chosenInput}
        onChange={setChosen}
      />
      <div className="flex flex-wrap gap-3">
        <Button type="submit" busy={busy}>
          Save
        </Button>
        <Button
          type="button"
          kind="quiet"
          unavailable={busy}
          onPress={onCancel}
        >
          Cancel
        </Button>
      </div>
    </form>
  );
}

interface ListProps {
  state: DevicesState;
  devices: Devices;
  onDone: (words: string) => void;
  now: Date;
}

const phones = /iPhone|iPad|Android/;

function SignedInDevices({
  state,
  devices,
  session,
  onDone,
  now,
}: ListProps & { session: Session }) {
  const { target: list, focus } = useFocusAfter<HTMLUListElement>();
  const [ending, setEnding] = useState<string>();
  const [problem, setProblem] = useState<string>();

  const end = async (id: string, name: string, current: boolean) => {
    setEnding(id);
    const outcome = await (current ? session.signOut() : devices.end(id));
    setEnding(undefined);
    setProblem(outcome.ok ? undefined : refusalWords(outcome));
    if (outcome.ok && !current) {
      onDone(`${name} is signed out.`);
      focus();
    }
  };

  return (
    <Section title="Signed-in devices">
      {problem ? (
        <Banner headline="JamJar could not sign that device out.">
          {problem}
        </Banner>
      ) : null}
      <Rows label="Signed-in devices" listRef={list}>
        {state.devices.map((device) => {
          const name = deviceName(device.user_agent);
          const expires = `signs out ${momentWords(new Date(device.expires_at), now)}`;
          return (
            <ListRow
              key={device.id}
              title={name}
              icon={
                phones.test(device.user_agent) ? DeviceMobileIcon : DesktopIcon
              }
              tag={device.current ? "This device" : undefined}
              sub={`Last used ${sinceWords(new Date(device.last_used_at), now)} · ${expires}`}
            >
              <IconButton
                type="button"
                quiet
                name={device.current ? "Sign out" : `Sign out ${name}`}
                icon={SignOutIcon}
                busy={ending === device.id}
                onPress={() => void end(device.id, name, device.current)}
              />
            </ListRow>
          );
        })}
      </Rows>
    </Section>
  );
}

function Passkeys({ state, devices, onDone, now }: ListProps) {
  const { target: list, focus } = useFocusAfter<HTMLUListElement>();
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
      onDone(`The passkey ${passkey.name} is removed.`);
      focus();
    }
  };

  const usable = state.passkeysAvailable && devices.canAddPasskey();
  return (
    <Section
      title="Passkeys"
      action={
        usable && !adding ? (
          <AddButton name="Add a passkey" onPress={() => setAdding(true)} />
        ) : null
      }
    >
      {problem ? (
        <Banner headline="JamJar could not remove that passkey.">
          {problem}
        </Banner>
      ) : null}
      {usable && adding ? (
        <Well>
          <PasskeyForm
            devices={devices}
            onLeft={(added) => {
              setAdding(false);
              onDone(added ? `The passkey ${added} is added.` : "");
              focus();
            }}
          />
        </Well>
      ) : null}
      <Rows label="Passkeys" listRef={list}>
        {state.passkeys.map((passkey) => (
          <ListRow
            key={passkey.id}
            title={passkey.name}
            icon={FingerprintIcon}
            sub={
              passkey.last_used_at
                ? `Last used ${sinceWords(new Date(passkey.last_used_at), now)}`
                : `Added ${dayOf(new Date(passkey.created_at), now)} · not used yet`
            }
          >
            <IconButton
              type="button"
              quiet
              name={`Remove the passkey ${passkey.name}`}
              icon={TrashIcon}
              onPress={() => setRemoving(passkey)}
            />
          </ListRow>
        ))}
      </Rows>
      {usable ? null : (
        <p className="text-small text-ink-muted">
          {state.passkeysAvailable
            ? "This browser can’t add a passkey. Open JamJar in another one to add it there."
            : "Passkeys need JamJar to be at an https address with a domain name, or at localhost. The README says how to change its address."}
        </p>
      )}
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
        <Button type="submit" busy={busy}>
          Add this passkey
        </Button>
        <Button
          type="button"
          kind="quiet"
          unavailable={busy}
          onPress={() => onLeft()}
        >
          Cancel
        </Button>
      </div>
    </form>
  );
}
