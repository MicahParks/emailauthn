import { createClient } from "emailauthn";

const client = createClient({
  apiKey: process.env.EMAILAUTHN_API_KEY!,
  baseUrl: process.env.EMAILAUTHN_BASE_URL!,
});
