let created = client
    .groups
    .create_group(v1::CreateGroupRequest {
        group: v1::Group {
            display_name: Some("Staff".into()),
            description: Some("Everyone at Example.".into()),
            auto_join: Some(v1::GroupAutoJoin::Domains.into()),
            auto_join_domains: vec!["example.com".into()],
            ..Default::default()
        }
        .into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let group = created.group;
