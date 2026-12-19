import { slugify } from "../../../docs/vite.mts";
import { snippetExample } from "./examples.mjs";
import { aipLinks } from "./proto.mjs";

export function buildPaths({ services, model, ref, docsUrl }) {
  const paths = {};
  const tags = [];
  for (const service of services) {
    const serviceModel = model.services.find((s) => s.name === service.name);
    const page = `${docsUrl}/reference/${slugify(service.name)}`;
    tags.push({
      name: service.name,
      description: aipLinks(serviceModel.description),
      externalDocs: { url: page },
    });
    for (const method of service.methods) {
      const methodModel = serviceModel.methods.find((m) => m.name === method.name);
      const sample = snippetExample(slugify(method.name));
      const media = (desc, value) => {
        const content = { schema: ref(desc) };
        if (value) {
          content.example = value;
        }
        return { "application/json": content };
      };
      paths[`/${service.typeName}/${method.name}`] = {
        post: {
          operationId: `${service.name}_${method.name}`,
          summary: method.name,
          description: [
            aipLinks(methodModel.description),
            methodModel.accepts,
            !methodModel.built && "Not built yet: the server answers `unimplemented`.",
          ]
            .filter(Boolean)
            .join("\n\n"),
          tags: [service.name],
          externalDocs: { url: `${page}#${slugify(method.name)}` },
          security: [
            methodModel.secretKey && { secretKey: [] },
            methodModel.publishable && { publishableKey: [] },
            methodModel.accessToken && { accessToken: [] },
          ].filter(Boolean),
          parameters: [{ $ref: "#/components/parameters/ConnectProtocolVersion" }],
          requestBody: {
            required: true,
            content: media(method.input, sample.request),
          },
          responses: {
            200: {
              description: `The ${method.output.name}.`,
              content: media(method.output, sample.response),
            },
            "4XX": { $ref: "#/components/responses/Error" },
            "5XX": { $ref: "#/components/responses/Error" },
          },
        },
      };
    }
  }
  return { paths, tags };
}

const header = (name, description, example) => ({
  name,
  in: "header",
  required: true,
  description,
  schema: { type: "string" },
  example,
});

export function buildWebhooks({ event, ref, webhooksUrl }) {
  return {
    event: {
      post: {
        operationId: "Webhook_Event",
        summary: "Event",
        description: [
          "EmailAuthn POSTs each event a webhook endpoint subscribes to. Verify `EmailAuthn-Signature` before trusting the body: `v1` is the hex HMAC-SHA256 of `{t}.{body}` under the endpoint's signing secret, and every SDK has a helper for it.",
          "Inside the body, `type` is the enum name, such as `EVENT_TYPE_SIGN_IN_SUCCEEDED`; the dotted form is in the `EmailAuthn-Event` header. Ignore fields and event types you do not know.",
        ].join("\n\n"),
        tags: ["Webhooks"],
        externalDocs: { url: webhooksUrl },
        security: [],
        parameters: [
          header("EmailAuthn-Event", "The event type, dotted.", "sign_in.succeeded"),
          header(
            "EmailAuthn-Event-Id",
            "The event's ID, the same on every retry: deduplicate on it.",
          ),
          header("EmailAuthn-Delivery-Id", "The ID of this event's delivery to this endpoint."),
          header("EmailAuthn-Signature", "`t={unix seconds},v1={hex signature}`."),
        ],
        requestBody: {
          required: true,
          content: {
            "application/json": {
              schema: ref(event),
              example: snippetExample("webhook-event").response,
            },
          },
        },
        responses: {
          "2XX": {
            description:
              "Received. Answer within 10 seconds; any other status, a timeout, or a redirect is retried on the schedule in the webhooks guide.",
          },
        },
      },
    },
  };
}
