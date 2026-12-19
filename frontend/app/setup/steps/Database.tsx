import "@awesome.me/webawesome-pro/dist/components/input/input.js";
import { DatabaseChoice } from "~/gen/emailauthn/setup/v1/setup_pb";
import { FieldHint } from "~/ui/FieldHint";
import { inputValue } from "~/ui/form";
import { Choices, Panel, SettingField } from "../fields";
import { DATABASE_TITLES } from "../labels";
import { composeDatabaseAvailable, databaseOf, FIELDS, NAMES } from "../model";
import { useIssue, useSetup } from "../session";
import { StepForm } from "../Shell";

function PostgresPassword() {
  const { answers, change } = useSetup();
  const error = useIssue(FIELDS.postgresPassword);
  return (
    <wa-input
      label="PostgreSQL password"
      type="password"
      passwordToggle
      autocomplete="new-password"
      autocapitalize="off"
      spellcheck={false}
      data-invalid={error ? "" : undefined}
      value={answers.postgresPassword}
      onInput={(event) =>
        change(
          { postgresPassword: inputValue(event) },
          FIELDS.postgresPassword,
          NAMES.postgresPassword,
        )
      }
    >
      <FieldHint
        hint="Leave it empty for a new instance: setup generates one. To keep a database volume you already have, enter the password it was created with. Letters, digits, - and _ only."
        error={error}
      />
    </wa-input>
  );
}

export function DatabaseStep() {
  const { answers, change } = useSetup();
  const compose = composeDatabaseAvailable(answers);
  const database = databaseOf(answers);
  return (
    <StepForm
      title="Database"
      lede="EmailAuthn keeps everything in one PostgreSQL 18 database. The first start loads the schema, and each upgrade migrates it."
    >
      <Choices
        field={FIELDS.database}
        label="PostgreSQL"
        value={database}
        columns="sm:grid-cols-2"
        onChange={(next) => change({ database: next }, FIELDS.database)}
        choices={[
          {
            value: DatabaseChoice.COMPOSE,
            title: DATABASE_TITLES[DatabaseChoice.COMPOSE],
            badge: compose ? "Recommended" : undefined,
            disabled: !compose,
            description: compose
              ? "PostgreSQL 18 runs beside EmailAuthn, with its data in a Docker volume on the server. Back that volume up."
              : "This comes with the Compose file alone. Choose Docker Compose, and nothing else, under Path to use it.",
          },
          {
            value: DatabaseChoice.EXTERNAL,
            title: DATABASE_TITLES[DatabaseChoice.EXTERNAL],
            description: "A managed PostgreSQL 18 or your own server, named by its connection URL.",
          },
        ]}
      />
      <Panel>
        {database === DatabaseChoice.COMPOSE ? (
          <PostgresPassword />
        ) : (
          <SettingField name={NAMES.databaseUrl} />
        )}
      </Panel>
    </StepForm>
  );
}
