import { httpStatus } from "../../../docs/partials/errors.mjs";
import { listOf, SDKS } from "./assets.mjs";
import { buildPaths, buildWebhooks } from "./openapi-paths.mjs";
import { buildSchemas, fail, schemaRef } from "./openapi-schemas.mjs";

const site = {
  home: "https://emailauthn.com",
  url: "https://emailauthn.com/docs",
  api: "https://auth.example.com/api",
  support: "support@emailauthn.com",
};

function statuses() {
  const byStatus = Map.groupBy(Object.entries(httpStatus), ([, status]) => status);
  return [...byStatus]
    .map(([status, codes]) => `${codes.map(([code]) => `\`${code}\``).join(" and ")} ${status}`)
    .join(", ");
}

export function openapi(registry, model) {
  const pkg = model.package;
  const services = [...registry.files]
    .filter((file) => file.proto.package === pkg)
    .flatMap((file) => file.services);
  const { ref } = schemaRef(pkg);
  const event = registry.getMessage(`${pkg}.Event`) ?? fail(`${pkg}.Event is missing`);
  const webhooksUrl = `${site.url}/integrate/webhooks`;

  const schemas = buildSchemas({
    pkg,
    services,
    event,
    errors: model.errors.filter((error) => error.productApi),
    errorsUrl: `${site.url}/reference/errors`,
  });
  const methodsWhere = (accepted) =>
    model.services.flatMap((service) => service.methods.filter(accepted).map((m) => m.name));
  const publishable = methodsWhere((method) => method.publishable);
  const noSecretKey = methodsWhere((method) => !method.secretKey);
  const { paths, tags } = buildPaths({ services, model, ref, docsUrl: site.url });
  const webhooks = buildWebhooks({ event, ref, webhooksUrl });

  return {
    openapi: "3.1.1",
    info: {
      title: "EmailAuthn API",
      version: pkg,
      summary:
        "Sign-in flows for every method, users and their addresses and credentials, groups, sessions, and signed tokens.",
      description: [
        `The EmailAuthn product API, the Protobuf package \`${pkg}\`, described for tools that import OpenAPI.`,
        `Use the official SDK where your language has one: ${listOf(SDKS, "or")} (${site.url}/sdks). Call the HTTP API directly only from a language without one.`,
        `Every method is a Connect unary call: \`POST {baseUrl}/${pkg}.{Service}/{Method}\` with a JSON body and \`Authorization: Bearer <API key>\`. JSON follows the Protobuf mapping: lowerCamelCase field names, enum values by name, 64-bit integers as strings, timestamps as RFC 3339 strings, and a FieldMask as one comma-separated string. Send \`{}\` for a request with no fields. A failed call answers with a 4xx or 5xx status and a Connect error; branch on its reason, never on its message.`,
        `\`${pkg}\` only grows. Ignore fields you do not know, and treat an enum value or an error reason you have not seen as other.`,
        `Generated from the Protobuf definitions, like the reference at ${site.url}/reference.`,
      ].join("\n\n"),
      contact: {
        name: "EmailAuthn support",
        url: site.home,
        email: site.support,
      },
      license: { name: "Apache-2.0", identifier: "Apache-2.0" },
    },
    externalDocs: {
      description: "API reference",
      url: `${site.url}/reference`,
    },
    servers: [
      {
        url: "{baseUrl}",
        description: "Your instance.",
        variables: {
          baseUrl: {
            default: site.api,
            description: "Your instance's public URL plus `/api`.",
          },
        },
      },
    ],
    security: [{ secretKey: [] }],
    tags: [
      ...tags,
      {
        name: "Webhooks",
        description: "What EmailAuthn sends to your webhook endpoints.",
        externalDocs: { url: webhooksUrl },
      },
    ],
    paths,
    webhooks,
    components: {
      securitySchemes: {
        secretKey: {
          type: "http",
          scheme: "bearer",
          bearerFormat: "ea_sk_…",
          description: `A secret key, \`ea_sk_…\`. Every method${noSecretKey.length > 0 ? ` but ${noSecretKey.join(", ")}` : ""} accepts one. Keep it on a server.`,
        },
        publishableKey: {
          type: "http",
          scheme: "bearer",
          bearerFormat: "ea_pk_…",
          description: `A publishable key, \`ea_pk_…\`, which may ship in a browser or an app. Only ${publishable.join(", ")} accept one, and a browser's call is checked against the project's allowed origins.`,
        },
        accessToken: {
          type: "http",
          scheme: "bearer",
          bearerFormat: "JWT",
          description:
            "A user's access token, from a completed sign-in or `RefreshSession`. A method that accepts one acts only on that user, and a browser's call is checked against the project's allowed origins.",
        },
      },
      parameters: {
        ConnectProtocolVersion: {
          name: "Connect-Protocol-Version",
          in: "header",
          required: false,
          description:
            "Marks the request as Connect. Optional: the server treats a call without it the same way.",
          schema: { type: "string", enum: ["1"], default: "1" },
        },
      },
      responses: {
        Error: {
          description: `A Connect error. The HTTP status follows from \`code\`: ${statuses()}.`,
          content: {
            "application/json": {
              schema: { $ref: "#/components/schemas/ConnectError" },
            },
          },
        },
      },
      schemas,
    },
  };
}
