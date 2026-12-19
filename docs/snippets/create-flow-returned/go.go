request := emailauthnv1.CreateFlowRequest_builder{
	Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
	Email:  proto.String("ada@example.com"),
	SendEmail: emailauthnv1.SendEmailInput_builder{
		Delivery: emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED.Enum(),
	}.Build(),
}.Build()
created, err := client.Flows.CreateFlow(ctx, request)
if err != nil {
	return err
}
code, link := created.GetCode(), created.GetLink()
