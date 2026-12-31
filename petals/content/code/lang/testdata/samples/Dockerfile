# c
FROM golang:1.27 AS build
ARG VERSION=1
RUN apk add --no-cache git && \
    echo "$VERSION ${X:-1}"
COPY --from=build /a /b
CMD ["x", "run"]
