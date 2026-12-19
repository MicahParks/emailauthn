import 'dart:io' as io;

import 'package:connectrpc/connect.dart' as connect;
import 'package:connectrpc/io.dart' as connect_io;

({connect.HttpClient client, void Function() close}) createHttpClient() {
  final client = io.HttpClient();
  return (client: connect_io.createHttpClient(client), close: client.close);
}
