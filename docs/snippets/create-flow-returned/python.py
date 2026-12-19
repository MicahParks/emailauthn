from emailauthn.v1.email_pb import EmailDelivery
from emailauthn.v1.flow_pb import FlowIntent, SendEmailInput
from emailauthn.v1.flow_service_pb import CreateFlowRequest

created = client.flows.create_flow(
    CreateFlowRequest(
        intent=FlowIntent.SIGN_IN,
        email="ada@example.com",
        send_email=SendEmailInput(delivery=EmailDelivery.RETURNED),
    )
)
code = created.code
link = created.link
