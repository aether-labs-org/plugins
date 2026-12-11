mvn -B -q test-compile
tool version: Apache Maven 3.9.16, maven-compiler-plugin 3.15.0, javac 21.0.12.1 (Temurin)
2026-12-10
^\[(?P<severity>ERROR|WARNING)\] (?P<file>(?:[A-Za-z]:)?[^:\[\]]+\.(?:java|kt)):\[(?P<line>\d+)(?:,(?P<col>\d+))?\] (?P<message>.*)$
