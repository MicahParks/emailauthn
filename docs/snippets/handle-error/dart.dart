try {
  await client.flows.advanceFlow(
    AdvanceFlowRequest(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
      flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
      input: FlowInput(emailCode: '000000'),
    ),
  );
} on ConnectException catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.ERROR_REASON_CODE_INCORRECT:
      print('wrong code, try again');
    case ErrorReason.ERROR_REASON_CHALLENGE_EXPIRED ||
        ErrorReason.ERROR_REASON_CHALLENGE_FAILED:
      print('ask for a new code');
    case ErrorReason.ERROR_REASON_FLOW_EXPIRED ||
        ErrorReason.ERROR_REASON_FLOW_FAILED:
      print('start again');
    default:
      rethrow;
  }
}
