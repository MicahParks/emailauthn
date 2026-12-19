final response = await client.flows.getFlow(
  GetFlowRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
    flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
  ),
);
print(response.flow.state);
