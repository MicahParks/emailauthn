import 'package:connectrpc/connect.dart' as connect;
import 'package:connectrpc/web.dart' as connect_web;

({connect.HttpClient client, void Function() close}) createHttpClient() {
  return (
    client: connect_web.createHttpClient(credentials: 'omit'),
    close: () {},
  );
}
