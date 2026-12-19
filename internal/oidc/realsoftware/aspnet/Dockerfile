FROM mcr.microsoft.com/dotnet/sdk:11.0.101-alpine3.25 AS build
WORKDIR /src
COPY app.csproj ./
RUN dotnet restore
COPY Program.cs ./
RUN dotnet publish -c Release -o /out --no-restore

FROM mcr.microsoft.com/dotnet/aspnet:11.0.1-alpine3.25
WORKDIR /app
COPY --from=build /out ./
ENV ASPNETCORE_URLS=http://127.0.0.1:3668
USER app
ENTRYPOINT ["dotnet", "app.dll"]
