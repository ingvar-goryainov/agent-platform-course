import java.net.URI; import java.net.http.*;
public class Get { public static void main(String[] a) throws Exception {
  var r = HttpClient.newHttpClient().send(HttpRequest.newBuilder(URI.create("https://repo.maven.apache.org/maven2/junit/junit/4.13.2/junit-4.13.2.pom")).build(), HttpResponse.BodyHandlers.ofString());
  System.out.println("maven central: HTTP " + r.statusCode() + ", " + r.body().length() + " chars"); } }
