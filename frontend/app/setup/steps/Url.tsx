import { Tls } from "~/gen/emailauthn/setup/v1/setup_pb";
import { Choices, Panel, SettingField } from "../fields";
import { TLS_TITLES } from "../labels";
import { caddyAvailable, FIELDS, NAMES, tlsOf } from "../model";
import { useSetup } from "../session";
import { StepForm } from "../Shell";

export function UrlStep() {
  const { answers, change } = useSetup();
  const caddy = caddyAvailable(answers);
  const tls = tlsOf(answers);
  return (
    <StepForm
      title="Public URL and HTTPS"
      lede="Where browsers and SDKs reach the instance, and what terminates TLS in front of it."
    >
      <Panel>
        <SettingField name={NAMES.publicUrl} />
      </Panel>
      <Choices
        field={FIELDS.tls}
        label="HTTPS"
        value={tls}
        columns="sm:grid-cols-2"
        onChange={(next) => change({ tls: next }, FIELDS.tls)}
        choices={[
          {
            value: Tls.CADDY,
            title: TLS_TITLES[Tls.CADDY],
            badge: caddy ? "Recommended" : undefined,
            disabled: !caddy,
            description: caddy
              ? "Setup adds Caddy in front of EmailAuthn. It gets a certificate from Let's Encrypt at the first request and renews it. Ports 80 and 443 must reach the server."
              : "Caddy comes with the Compose file or the systemd unit. Include one of them under Path to choose it.",
          },
          {
            value: Tls.PROXY,
            title: TLS_TITLES[Tls.PROXY],
            description:
              "nginx, Traefik, a load balancer, or your platform's router terminates TLS and forwards plain HTTP to EmailAuthn on port 8080.",
          },
        ]}
      />
      {tls === Tls.PROXY && (
        <Panel>
          <SettingField
            name={NAMES.clientIpHeader}
            hint="The header your reverse proxy writes the client's address into; the rightmost address in it is used. Leave it empty for X-Forwarded-For."
          />
        </Panel>
      )}
    </StepForm>
  );
}
