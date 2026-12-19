import { createTokenVerifier, sessionName, userName } from "emailauthn";

const verifier = createTokenVerifier({
  issuer: "https://auth.example.com/api/projects/<project>",
});

const claims = await verifier.verify(accessToken);
const user = userName(verifier.project, claims.sub);
const session = sessionName(verifier.project, claims.sub, claims.sid);
