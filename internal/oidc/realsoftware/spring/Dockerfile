FROM maven:3.10.2-eclipse-temurin-27-alpine AS build
WORKDIR /src
COPY pom.xml ./
RUN mvn -B -q dependency:go-offline
COPY src ./src
RUN mvn -B -q package

FROM eclipse-temurin:27.0.1.1_4-jre-alpine
WORKDIR /app
COPY --from=build /src/target/app.jar ./app.jar
USER nobody
CMD ["java", "-jar", "app.jar"]
