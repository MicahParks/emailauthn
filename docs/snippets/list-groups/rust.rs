let response = client
    .groups
    .list_groups(
        v1::ListGroupsRequest::default()
            .with_page_size(50),
    )
    .await?
    .into_owned();
let groups = response.groups;
let next_page_token = response.next_page_token.unwrap_or_default();
