FROM golang:1.26-alpine AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY account/ ./account/
COPY tank/ ./tank/
COPY photo/ ./photo/

FROM source AS test
CMD ["go", "test", "./..."]

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -o /aquagraph .

FROM scratch AS runtime
COPY --from=build /aquagraph /aquagraph
USER 65532:65532
ENTRYPOINT ["/aquagraph"]
