import { ScalarType } from "@bufbuild/protobuf";

import { aipLinks, comment, fieldBehavior, takeSentence } from "./proto.mjs";

const connectCodes = [
  "canceled",
  "unknown",
  "invalid_argument",
  "deadline_exceeded",
  "not_found",
  "already_exists",
  "permission_denied",
  "resource_exhausted",
  "failed_precondition",
  "aborted",
  "out_of_range",
  "unimplemented",
  "internal",
  "unavailable",
  "data_loss",
  "unauthenticated",
];

const int32 = { type: "integer", format: "int32" };
const uint32 = {
  type: "integer",
  format: "int64",
  minimum: 0,
  maximum: 4294967295,
};
const int64 = { type: "string", format: "int64", pattern: "^-?[0-9]+$" };
const uint64 = { type: "string", format: "uint64", pattern: "^[0-9]+$" };

const scalars = {
  [ScalarType.DOUBLE]: { type: "number", format: "double" },
  [ScalarType.FLOAT]: { type: "number", format: "float" },
  [ScalarType.INT32]: int32,
  [ScalarType.SINT32]: int32,
  [ScalarType.SFIXED32]: int32,
  [ScalarType.UINT32]: uint32,
  [ScalarType.FIXED32]: uint32,
  [ScalarType.INT64]: int64,
  [ScalarType.SINT64]: int64,
  [ScalarType.SFIXED64]: int64,
  [ScalarType.UINT64]: uint64,
  [ScalarType.FIXED64]: uint64,
  [ScalarType.BOOL]: { type: "boolean" },
  [ScalarType.STRING]: { type: "string" },
  [ScalarType.BYTES]: { type: "string", contentEncoding: "base64" },
};

const duration = {
  type: "string",
  pattern: "^-?[0-9]+(\\.[0-9]{1,9})?s$",
  description: "Seconds with an `s` suffix, such as `1.5s`.",
};

const wellKnown = {
  "google.protobuf.Timestamp": {
    type: "string",
    format: "date-time",
    description: "RFC 3339, in UTC.",
  },
  "google.protobuf.Duration": duration,
  "google.protobuf.FieldMask": {
    type: "string",
    description: "Comma-separated lowerCamelCase field paths.",
  },
  "google.protobuf.Struct": { type: "object", additionalProperties: true },
  "google.protobuf.Value": {},
  "google.protobuf.ListValue": { type: "array", items: {} },
  "google.protobuf.Empty": { type: "object" },
  "google.protobuf.Any": {
    type: "object",
    required: ["@type"],
    properties: { "@type": { type: "string" } },
    additionalProperties: true,
  },
  "google.protobuf.BoolValue": scalars[ScalarType.BOOL],
  "google.protobuf.StringValue": scalars[ScalarType.STRING],
  "google.protobuf.BytesValue": scalars[ScalarType.BYTES],
  "google.protobuf.Int32Value": int32,
  "google.protobuf.UInt32Value": uint32,
  "google.protobuf.Int64Value": int64,
  "google.protobuf.UInt64Value": uint64,
  "google.protobuf.FloatValue": scalars[ScalarType.FLOAT],
  "google.protobuf.DoubleValue": scalars[ScalarType.DOUBLE],
};

export function fail(message) {
  throw new Error(`openapi: ${message}`);
}

export function schemaRef(pkg) {
  const key = (desc) =>
    desc.typeName.startsWith(`${pkg}.`)
      ? desc.typeName.slice(pkg.length + 1)
      : fail(`${desc.typeName} is outside ${pkg} and not a well-known type`);
  return { key, ref: (desc) => ({ $ref: `#/components/schemas/${key(desc)}` }) };
}

function join(...parts) {
  return parts.filter(Boolean).join(" ");
}

export function buildSchemas({ pkg, services, event, errors, errorsUrl }) {
  const { key, ref } = schemaRef(pkg);

  const messages = new Map();
  const enums = new Map();
  const inResponse = new Set();
  const visit = (desc, response) => {
    if (wellKnown[desc.typeName]) {
      return;
    }
    if (response) {
      if (inResponse.has(desc.typeName)) {
        return;
      }
      inResponse.add(desc.typeName);
    } else if (messages.has(desc.typeName)) {
      return;
    }
    messages.set(desc.typeName, desc);
    for (const field of desc.fields) {
      const target = field.message ?? field.enum;
      if (target?.kind === "enum") {
        enums.set(target.typeName, target);
      } else if (target) {
        visit(target, response);
      }
    }
  };
  const eventEnums = (desc, seen = new Set()) => {
    if (wellKnown[desc.typeName] || seen.has(desc.typeName)) {
      return;
    }
    seen.add(desc.typeName);
    for (const field of desc.fields) {
      const target = field.message ?? field.enum;
      if (target?.kind === "enum") {
        enums.set(target.typeName, target);
      } else if (target) {
        eventEnums(target, seen);
      }
    }
  };
  eventEnums(event);
  const updated = new Set();
  for (const service of services) {
    for (const method of service.methods) {
      if (method.name.startsWith("Update")) {
        for (const field of method.input.fields) {
          if (field.message) {
            updated.add(field.message.typeName);
          }
        }
      }
      if (method.methodKind !== "unary") {
        fail(`${service.name}.${method.name} is not unary`);
      }
      visit(method.input, false);
      visit(method.output, true);
    }
  }

  const valueSchema = (field, kind, sent) => {
    switch (kind) {
      case "scalar":
        return { ...scalars[field.scalar] };
      case "enum":
        return field.enum.typeName === "google.protobuf.NullValue"
          ? { type: "null" }
          : ref(field.enum);
      case "message":
        if (wellKnown[field.message.typeName]) {
          return { ...wellKnown[field.message.typeName] };
        }
        return sent ? messageSchema(field.message, sent) : ref(field.message);
    }
    return fail(`${field.parent.typeName}.${field.name} has kind ${kind}`);
  };

  const fieldSchema = (field, sent) => {
    switch (field.fieldKind) {
      case "list":
        return {
          type: "array",
          items: valueSchema(field, field.listKind, sent),
        };
      case "map":
        return {
          type: "object",
          additionalProperties: valueSchema(field, field.mapKind, sent),
        };
      default:
        return valueSchema(field, field.fieldKind, sent);
    }
  };

  const messageSchema = (desc, sent = null) => {
    if (sent?.has(desc.typeName)) {
      fail(`${desc.typeName} nests itself and cannot be inlined`);
    }
    if (sent) {
      sent = new Set([...sent, desc.typeName]);
    }
    const requestOnly = !sent && !inResponse.has(desc.typeName);
    const properties = {};
    const required = [];
    for (const field of desc.fields) {
      const behavior = fieldBehavior(field);
      let { description } = behavior;
      if (behavior.required && requestOnly) {
        required.push(field.jsonName);
      } else if (behavior.required) {
        description = join(description, "Required.");
      }
      const schema = fieldSchema(field, sent);
      if (description || schema.description) {
        schema.description = join(aipLinks(description), schema.description);
      }
      if (behavior.outputOnly && field.name === "name" && updated.has(desc.typeName)) {
        schema.description = join(
          schema.description,
          "Output only, except that an update request sends it to select the resource ([AIP-134](https://google.aip.dev/134)).",
        );
      } else if (behavior.outputOnly && !sent) {
        schema.readOnly = true;
      }
      properties[field.jsonName] = schema;
    }
    const notes = [aipLinks(comment(desc))];
    for (const oneof of desc.oneofs) {
      const [description, isRequired] = takeSentence(comment(oneof), "Required");
      notes.push(
        `Set ${isRequired ? "exactly" : "at most"} one of ${oneof.fields.map((f) => `\`${f.jsonName}\``).join(" or ")}.`,
        aipLinks(description),
      );
    }
    const schema = { type: "object" };
    if (join(...notes)) {
      schema.description = join(...notes);
    }
    schema.properties = properties;
    if (required.length > 0) {
      schema.required = required;
    }
    return schema;
  };

  const enumSchema = (desc) => {
    const lines = desc.values.map(
      (value) => `- \`${value.name}\`${comment(value) ? `: ${aipLinks(comment(value))}` : ""}`,
    );
    return {
      type: "string",
      description: [aipLinks(comment(desc)), ...lines].filter(Boolean).join("\n"),
      enum: desc.values.map((value) => value.name),
    };
  };

  const schemas = {};
  for (const desc of [...messages.values()].sort((a, b) => key(a).localeCompare(key(b)))) {
    schemas[key(desc)] = messageSchema(desc);
  }
  for (const desc of [...enums.values()].sort((a, b) => key(a).localeCompare(key(b)))) {
    schemas[key(desc)] = enumSchema(desc);
  }
  schemas[key(event)] = messageSchema(event, new Set());

  if (Object.keys(schemas).some((name) => name.startsWith("Connect"))) {
    fail("a message name collides with the Connect error schemas");
  }
  return Object.assign(schemas, connectErrorSchemas(errors, errorsUrl));
}

function connectErrorSchemas(errors, errorsUrl) {
  return {
    ConnectError: {
      type: "object",
      description:
        "The body of every failed call. Branch on the `ErrorInfo` reason in `details`, never on `message`.",
      required: ["code"],
      properties: {
        code: {
          type: "string",
          description: "The Connect code. The HTTP status follows from it.",
          enum: connectCodes,
        },
        message: {
          type: "string",
          description: "For a developer to read. It may change; do not parse it.",
        },
        details: {
          type: "array",
          items: { $ref: "#/components/schemas/ConnectErrorDetail" },
        },
      },
    },
    ConnectErrorDetail: {
      type: "object",
      required: ["type", "value"],
      properties: {
        type: {
          type: "string",
          description: "The detail's Protobuf message name.",
          examples: ["google.rpc.ErrorInfo", "google.rpc.RetryInfo"],
        },
        value: {
          type: "string",
          contentEncoding: "base64",
          description: "The detail as base64 Protobuf.",
        },
        debug: {
          description:
            "The same detail as JSON: an `ErrorInfo` when `type` is `google.rpc.ErrorInfo`, a `RetryInfo` when it is `google.rpc.RetryInfo`.",
          anyOf: [
            { $ref: "#/components/schemas/ErrorInfo" },
            { $ref: "#/components/schemas/RetryInfo" },
          ],
        },
      },
    },
    ErrorInfo: {
      type: "object",
      description: `\`google.rpc.ErrorInfo\`. Every error EmailAuthn raises on purpose carries one. See ${errorsUrl}.`,
      properties: {
        reason: {
          type: "string",
          description: `The \`ErrorReason\` value's name without its \`ERROR_REASON_\` prefix: ${errors.map((error) => `\`${error.reason}\``).join(", ")}. More may be added; treat one you do not know as unspecified.`,
        },
        domain: { type: "string", const: "emailauthn.com" },
      },
    },
    RetryInfo: {
      type: "object",
      description:
        "`google.rpc.RetryInfo`, sent with `RATE_LIMITED`: how long to wait before trying the call again.",
      properties: {
        retryDelay: duration,
      },
    },
  };
}
