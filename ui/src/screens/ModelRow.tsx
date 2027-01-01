import { CaretDownIcon } from "@phosphor-icons/react";
import type { Jobs, Provider } from "../core/jobs";
import { FieldError } from "../parts/Field";
import { ListRow } from "../parts/ListRow";
import { Panel } from "../parts/Panel";
import { ModelPicker } from "./ModelPicker";

interface ModelRowProps {
  jobs: Jobs;
  providers: Provider[];
  providersSaved: number;
  title: string;
  user: string;
  current: string;
  onSave: (model: string) => Promise<string | undefined>;
}

export function ModelRow({
  title,
  current,
  providers,
  onSave,
  ...picking
}: ModelRowProps) {
  const [maker] = current.split("/", 1);
  const lost =
    current !== "" &&
    !providers.some(({ id, state }) => id === maker && state === "on");
  const shown =
    current === "" ? "Choose a model" : current.slice(current.indexOf("/") + 1);
  return (
    <ListRow
      title={title}
      under
      sub={
        lost ? <FieldError>Its provider is not turned on.</FieldError> : null
      }
    >
      <Panel
        name={title}
        hover={`${title}: ${current === "" ? "no model chosen" : current}`}
        stretched
        width="form"
        face={
          <>
            <span className="min-w-0 truncate pl-3 max-wide:flex-1 max-wide:text-left">
              {shown}
            </span>
            <CaretDownIcon
              weight="bold"
              className="mr-3 size-4 flex-none"
              aria-hidden="true"
            />
          </>
        }
      >
        {(close) => (
          <ModelPicker
            {...picking}
            providers={providers}
            current={current}
            onSave={async (model) => {
              const refused = await onSave(model);
              if (refused === undefined) {
                close();
              }
              return refused;
            }}
          />
        )}
      </Panel>
    </ListRow>
  );
}
