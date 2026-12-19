import 'dart:convert';
import 'dart:io';

const pages = {
  '/': ('index.html', 'text/html; charset=utf-8'),
  '/app.js': ('app.js', 'text/javascript'),
  '/style.css': ('style.css', 'text/css'),
};

Future<void> main() async {
  final port = int.tryParse(Platform.environment['PORT'] ?? '') ?? 8080;
  final server = await HttpServer.bind(InternetAddress.anyIPv4, port);
  print('listening on :$port');
  server.listen(handle);
}

Future<void> handle(HttpRequest request) async {
  final path = request.uri.path;
  if (request.method == 'GET' && path == '/api/me') {
    return me(request);
  }
  final page = pages[path];
  if (request.method != 'GET' || page == null) {
    return sendJson(request.response, HttpStatus.notFound, {'error': 'not found'});
  }
  request.response.headers.contentType = ContentType.parse(page.$2);
  await request.response.addStream(File('public/${page.$1}').openRead());
  await request.response.close();
}

// TODO: sign-in. Nobody can sign in yet, so everyone is signed out.
Future<void> me(HttpRequest request) =>
    sendJson(request.response, HttpStatus.unauthorized, {'error': 'signed out'});

Future<void> sendJson(HttpResponse response, int status, Object body) async {
  response.statusCode = status;
  response.headers.contentType = ContentType.json;
  response.write(jsonEncode(body));
  await response.close();
}
