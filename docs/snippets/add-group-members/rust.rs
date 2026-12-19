let added = client
    .groups
    .add_group_members(v1::AddGroupMembersRequest {
        group: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c".into()),
        users: vec![
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e".into(),
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb".into(),
        ],
        ..Default::default()
    })
    .await?
    .into_owned();
let group = added.group;
