import { ScalarType } from "@bufbuild/protobuf";
import * as fs from "node:fs";
import * as path from "node:path";

import { configNotes } from "../../../docs/partials/config.mjs";
import {
  errorNotes,
  httpStatus,
  managementHttpStatus,
  managementPackages,
  oauthErrors,
  oauthPackages,
  productPackages,
} from "../../../docs/partials/errors.mjs";
import { listOf } from "./assets.mjs";
import { builtMethods, callerLists, eventTypeText, scanErrors, scanOAuth } from "./go-source.mjs";
import { REPO } from "./pages.mjs";
import { comment, fieldBehavior, takeSentence } from "./proto.mjs";
import { fail, pageOf, PKG } from "./reference-common.mjs";

const wellKnown = {
  "google.protobuf.Timestamp": "Timestamp",
  "google.protobuf.Struct": "Struct",
  "google.protobuf.FieldMask": "FieldMask",
  "google.protobuf.Duration": "Duration",
  "google.protobuf.Empty": "Empty",
};

function shortName(typeName) {
  return wellKnown[typeName] ?? typeName.slice(typeName.lastIndexOf(".") + 1);
}

function fieldModel(field) {
  if (field.fieldKind === "map") {
    fail(`${field.parent.name}.${field.name}: map fields are not rendered yet`);
  }
  const { description, required, outputOnly } = fieldBehavior(field);
  const model = {
    name: field.name,
    jsonName: field.jsonName,
    type:
      field.fieldKind === "scalar" || (field.fieldKind === "list" && field.listKind === "scalar")
        ? ScalarType[field.scalar].toLowerCase()
        : shortName((field.message ?? field.enum).typeName),
    kind: field.fieldKind === "list" ? field.listKind : field.fieldKind,
    repeated: field.fieldKind === "list",
    description,
  };
  const target = field.message ?? field.enum;
  if (target && !wellKnown[target.typeName]) {
    model.ref = target.name;
  }
  if (field.oneof) {
    model.oneof = field.oneof.name;
  }
  if (required) {
    model.required = true;
  }
  if (outputOnly) {
    model.outputOnly = true;
  }
  return model;
}

function messageModel(message) {
  const model = {
    name: message.name,
    file: `${message.file.name}.proto`,
    description: comment(message),
    fields: message.fields.map(fieldModel),
  };
  if (message.oneofs.length > 0) {
    model.oneofs = message.oneofs.map((oneof) => {
      const [description, required] = takeSentence(comment(oneof), "Required");
      return {
        name: oneof.name,
        fields: oneof.fields.map((field) => field.jsonName),
        description,
        required,
      };
    });
  }
  return model;
}

function enumModel(desc) {
  return {
    name: desc.name,
    file: `${desc.file.name}.proto`,
    description: comment(desc),
    values: desc.values.map((value) => ({
      name: value.name,
      number: value.number,
      description: comment(value),
    })),
  };
}

function accepts({ secretKey, publishable, accessToken }) {
  const kinds = [
    secretKey && "a secret key",
    publishable && "a publishable key",
    accessToken && "a user's access token",
  ].filter(Boolean);
  return kinds.length === 1 ? `Accepts ${kinds[0]} only.` : `Accepts ${listOf(kinds, "or")}.`;
}

function errorsModel(reasons) {
  const scanned = scanErrors(productPackages);
  const management = scanErrors(managementPackages);
  const oauth = scanOAuth();
  const problems = [];
  const errors = [];
  const unlistedCodes = (reason, note, seen) => {
    for (const code of seen?.codes ?? []) {
      if (!note.codes.includes(code)) {
        problems.push(
          `${reason} is returned with ${code} in ${[...seen.files].join(", ")} but errors.mjs lists ${note.codes.join(", ")}`,
        );
      }
    }
  };
  for (const value of reasons.values) {
    if (value.number === 0) {
      continue;
    }
    const reason = value.name.replace(/^ERROR_REASON_/, "");
    const note = errorNotes[reason];
    if (!note) {
      problems.push(`${reason} has no entry in docs/partials/errors.mjs`);
      continue;
    }
    const seen = scanned.get(reason);
    unlistedCodes(reason, note, seen);
    for (const flag of ["managementApi", "oauth", "reserved"]) {
      if (note[flag] && seen) {
        problems.push(
          `${reason} is marked ${flag}: true but ${[...seen.files].join(", ")} returns it`,
        );
      }
    }
    if (!note.managementApi && !note.oauth && !note.reserved && !seen) {
      problems.push(
        `${reason} is not returned by any of ${productPackages.join(", ")}; mark it managementApi: true, oauth: [...], or reserved: true`,
      );
    }
    if (note.managementApi) {
      unlistedCodes(reason, note, management.get(reason));
    }
    if (note.oauth) {
      if (!oauth.found.has(reason)) {
        problems.push(`${reason} is marked oauth but ${oauthPackages.join(", ")} never returns it`);
      }
      for (const code of note.oauth.filter((code) => code !== "error page")) {
        if (!oauthErrors.includes(code) || !oauth.codes.has(code)) {
          problems.push(
            `${reason} lists the OAuth error ${code}, which ${oauthPackages.join(", ")} never sends`,
          );
        }
      }
    }
    if (note.reserved || note.oauth ? note.codes.length > 0 : note.codes.length === 0) {
      problems.push(
        `${reason}: list codes for a reason the product or management API returns, and none for a reserved or OAuth one`,
      );
    }
    const statuses = note.managementApi ? managementHttpStatus : httpStatus;
    for (const code of note.codes) {
      if (!(code in statuses)) {
        problems.push(`${code} has no HTTP status in errors.mjs`);
      }
    }
    errors.push({
      reason,
      number: value.number,
      comment: comment(value),
      codes: note.codes,
      http: note.codes.map((code) => statuses[code]),
      productApi: !note.managementApi && !note.oauth && !note.reserved,
      managementApi: Boolean(note.managementApi),
      oauth: note.oauth ?? [],
      reserved: Boolean(note.reserved),
      when: note.when,
      sources: [...(seen?.files ?? [])].sort(),
    });
  }
  for (const reason of Object.keys(errorNotes)) {
    if (!reasons.values.some((v) => v.name === `ERROR_REASON_${reason}`)) {
      problems.push(`errors.mjs describes ${reason}, which error_reason.proto no longer has`);
    }
  }
  if (problems.length > 0) {
    fail(problems.join("\n"));
  }
  return errors;
}

function eventTypesModel(desc) {
  const sent = eventTypeText();
  const catalog = JSON.parse(
    fs.readFileSync(path.join(REPO, "internal/securitylog/catalog.json"), "utf8"),
  );
  return desc.values
    .filter((value) => value.number !== 0)
    .map((value) => {
      const text = comment(value);
      const match = text.match(/`([a-z_]+\.[a-z_]+)`/);
      const expected = sent(value.name);
      if (match?.[1] !== expected) {
        fail(
          `${value.name}: the comment names \`${match?.[1]}\` but the server sends \`${expected}\` (wire.EventTypeText)`,
        );
      }
      const rest = text.slice(match.index + match[0].length).replace(/^[:;,]?\s*/, "");
      if (!catalog[expected]) {
        fail(`${value.name}: internal/securitylog/catalog.json does not list \`${expected}\``);
      }
      return {
        name: value.name,
        number: value.number,
        header: expected,
        description: rest.charAt(0).toUpperCase() + rest.slice(1),
        detail: catalog[expected],
      };
    });
}

function configModel() {
  const variables = JSON.parse(fs.readFileSync(path.join(REPO, "docs/variables.json"), "utf8"));
  const problems = [];
  const settings = variables.map((variable) => {
    const note = configNotes[variable.name];
    if (!note) {
      problems.push(`${variable.name} has no entry in docs/partials/config.mjs`);
    }
    return {
      env: variable.name,
      secret: variable.secret ?? false,
      required: variable.required ?? "",
      default: variable.default ?? "",
      description: note?.description,
    };
  });
  for (const name of Object.keys(configNotes)) {
    if (!variables.some((variable) => variable.name === name)) {
      problems.push(
        `docs/partials/config.mjs describes ${name}, which internal/config no longer has`,
      );
    }
  }
  if (problems.length > 0) {
    fail(problems.join("\n"));
  }
  return settings;
}

export function buildModel(registry) {
  const files = [...registry.files].filter((file) => file.proto.package === PKG);
  const callers = callerLists();
  const built = builtMethods();
  const model = { package: PKG, services: [], messages: [], enums: [] };
  const requestResponse = new Set();

  for (const file of files) {
    for (const service of file.services) {
      const serviceComment = comment(service);
      const methods = service.methods.map((method) => {
        const description = comment(method);
        const procedure = `${service.name}.${method.name}`;
        const publishable = callers.publishable.includes(procedure);
        const secretOnly =
          /Secret key only/.test(description) ||
          (/Secret key only/.test(serviceComment) &&
            !/publishable|access token/i.test(description));
        if (secretOnly ? publishable : !publishable && /publishable/i.test(description)) {
          fail(
            `${procedure}: the proto comment and publishableProcedures in internal/rpc/product/auth.go disagree about publishable keys`,
          );
        }
        const credentials = {
          secretKey: !/access token only/i.test(description),
          publishable,
          accessToken:
            !secretOnly &&
            (callers.user.includes(procedure) || callers.userServices.includes(service.name)),
        };
        requestResponse.add(method.input.name).add(method.output.name);
        return {
          name: method.name,
          procedure: `/${service.typeName}/${method.name}`,
          description,
          ...credentials,
          accepts: accepts(credentials),
          built: built.has(method.name),
          request: method.input.name,
          response: method.output.name,
        };
      });
      const lead = serviceComment || pageOf(`${file.name}.proto`).lead;
      if (!lead) {
        fail(`${service.name} has no comment to lead its reference page`);
      }
      model.services.push({
        name: service.name,
        file: `${file.name}.proto`,
        description: lead,
        methods,
      });
    }
    model.messages.push(...file.messages.map(messageModel));
    model.enums.push(...file.enums.map(enumModel));
  }
  for (const procedure of [...callers.publishable, ...callers.user]) {
    const [service, method] = procedure.split(".");
    if (!model.services.find((s) => s.name === service)?.methods.some((m) => m.name === method)) {
      fail(`internal/rpc/product/auth.go names ${procedure}, which the proto does not define`);
    }
  }
  for (const message of model.messages) {
    if (requestResponse.has(message.name)) {
      message.rpc = true;
    }
  }
  model.config = configModel();
  model.errors = errorsModel(registry.getEnum(`${PKG}.ErrorReason`));
  model.eventTypes = eventTypesModel(registry.getEnum(`${PKG}.EventType`));
  return model;
}
