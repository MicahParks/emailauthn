using System.Reflection;
using System.Text;
using System.Text.Json;
using Microsoft.AspNetCore.Authentication;
using Microsoft.AspNetCore.Authentication.Cookies;
using Microsoft.AspNetCore.Authentication.OpenIdConnect;

var builder = WebApplication.CreateBuilder(args);
var adminsGroup = builder.Configuration["ADMINS_GROUP"] ?? "";

builder.Services
    .AddAuthentication(options =>
    {
        options.DefaultScheme = CookieAuthenticationDefaults.AuthenticationScheme;
        options.DefaultChallengeScheme = OpenIdConnectDefaults.AuthenticationScheme;
    })
    .AddCookie()
    .AddOpenIdConnect(options =>
    {
        options.Authority = builder.Configuration["ISSUER"];
        options.ClientId = builder.Configuration["CLIENT_ID"];
        options.ClientSecret = builder.Configuration["CLIENT_SECRET"];
        options.ResponseType = "code";
        options.RequireHttpsMetadata = false;
        options.SaveTokens = true;
        options.MapInboundClaims = false;
        options.GetClaimsFromUserInfoEndpoint = true;
        options.Scope.Add("email");
        options.Scope.Add("groups");
        options.TokenValidationParameters.NameClaimType = "email";
        options.TokenValidationParameters.RoleClaimType = "groups";
    });

builder.Services.AddAuthorizationBuilder()
    .AddPolicy("admins", policy => policy.RequireClaim("groups", adminsGroup));

var app = builder.Build();
app.UseAuthentication();
app.UseAuthorization();

app.MapGet("/healthz", () => Results.Json(new { ok = true }));

app.MapGet("/version", () => Results.Json(new
{
    aspnetCore = typeof(OpenIdConnectHandler).Assembly.GetCustomAttribute<AssemblyInformationalVersionAttribute>()?.InformationalVersion.Split('+')[0],
    dotnet = Environment.Version.ToString(),
}));

app.MapGet("/login", () => Results.Challenge(new AuthenticationProperties { RedirectUri = "/me" }, [OpenIdConnectDefaults.AuthenticationScheme]));

app.MapGet("/me", async (HttpContext context) =>
{
    var idToken = await context.GetTokenAsync("id_token") ?? "";
    var accessToken = await context.GetTokenAsync("access_token");
    var header = JsonDocument.Parse(Encoding.UTF8.GetString(Base64UrlDecode(idToken.Split('.')[0])));
    return Results.Json(new
    {
        email = context.User.Identity?.Name,
        name = context.User.FindFirst("name")?.Value,
        groups = context.User.FindAll("groups").Select(c => c.Value).ToArray(),
        isAdmin = context.User.IsInRole(adminsGroup),
        savedIdToken = idToken != "",
        savedAccessToken = accessToken is not null,
        alg = header.RootElement.GetProperty("alg").GetString(),
    });
}).RequireAuthorization();

app.MapGet("/admin", () => Results.Json(new { admin = true })).RequireAuthorization("admins");

app.MapPost("/logout", () => Results.SignOut(
    new AuthenticationProperties { RedirectUri = "/signed-out" },
    [CookieAuthenticationDefaults.AuthenticationScheme, OpenIdConnectDefaults.AuthenticationScheme]));

app.MapGet("/signed-out", () => Results.Json(new { signedOut = true }));

app.Run();

static byte[] Base64UrlDecode(string s)
{
    s = s.Replace('-', '+').Replace('_', '/');
    return Convert.FromBase64String(s.PadRight(s.Length + (4 - s.Length % 4) % 4, '='));
}
