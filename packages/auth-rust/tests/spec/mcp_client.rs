use rmcp::ServiceExt as _;
use rmcp::model::CallToolRequestParams;
use rmcp::transport::StreamableHttpClientTransport;
use rmcp::transport::streamable_http_client::StreamableHttpClientTransportConfig;
use zitadel_auth::client::ZitadelMcpClient;
use zitadel_auth::failure::ZitadelAuthError;

use crate::fixture::{app_with, location};
use crate::mcp_server::serve_mcp;

#[tokio::test]
async fn logs_in_and_reaches_a_protected_server() {
    let mut app = app_with("zitadel", |builder| {
        builder.allowed_private_hosts(["127.0.0.1", "localhost"])
    })
    .await;
    let address = serve_mcp(&mut app);
    let client = ZitadelMcpClient::new(&app.auth)
        .unwrap()
        .app_client_servers([address.trim_end_matches("/mcp")])
        .unwrap();
    let refused = client.connect(&address, "ada").await.err().unwrap();
    let ZitadelAuthError::LoginRequired {
        login_url: Some(login),
        ..
    } = refused
    else {
        panic!("{refused:?}");
    };

    let at_server = app.still.get(login.to_string()).send().await.unwrap();
    let callback = http::Request::get(location(&at_server))
        .body(())
        .unwrap()
        .into_parts()
        .0;
    let transport = client.finish(&callback, "ada").await.unwrap();
    let session = ()
        .serve(StreamableHttpClientTransport::with_client(
            transport,
            StreamableHttpClientTransportConfig::with_uri(address.as_str()),
        ))
        .await
        .unwrap();

    let result = session.call_tool(CallToolRequestParams::new("list")).await;

    assert!(format!("{result:?}").contains("none"), "{result:?}");
}

#[tokio::test]
async fn refuses_a_server_with_a_private_address() {
    let app = app_with("zitadel", |builder| builder).await;
    let client = ZitadelMcpClient::new(&app.auth).unwrap();

    let error = client
        .connect("https://127.0.0.1/mcp", "ada")
        .await
        .err()
        .unwrap();

    assert!(!error.code().as_str().is_empty());
}
