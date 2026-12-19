import {
  EventType,
  WebhookSignatureError,
  verifyWebhook,
  webhookSignatureHeader,
} from "emailauthn";

export async function POST(request: Request): Promise<Response> {
  try {
    const event = await verifyWebhook({
      secret: process.env.EMAILAUTHN_WEBHOOK_SECRET!,
      signature: request.headers.get(webhookSignatureHeader),
      body: await request.text(),
    });
    if (event.type === EventType.USER_CREATED) {
      console.log("user created:", event.user?.name);
    }
    return new Response(null, { status: 204 });
  } catch (error) {
    if (error instanceof WebhookSignatureError) {
      return new Response("invalid signature", { status: 400 });
    }
    throw error;
  }
}
