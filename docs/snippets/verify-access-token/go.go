// Create the verifier once: it keeps the key set fresh until ctx ends.
issuer := "https://auth.example.com/api/projects/<project>"
verifier, err := emailauthn.NewTokenVerifier(ctx, issuer)
if err != nil {
	return err
}

claims, err := verifier.Verify(ctx, accessToken)
if err != nil {
	return err
}
userName := emailauthn.UserName(verifier.Project(), claims.Subject)
sessionName := emailauthn.SessionName(verifier.Project(), claims.Subject, claims.SessionID)
