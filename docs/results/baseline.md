# Baseline (no protection)
sh scripts/broadcast.sh deploy/configs/good.json
pushed deploy/configs/good.json to all regions
docker compose -f deploy/compose.yaml up -d --build
 Image cpguard-demo Building 
#1 [internal] load local bake definitions
#1 reading from stdin 510B done
#1 DONE 0.0s

#2 [internal] load build definition from Dockerfile.demo
#2 transferring dockerfile: 264B 0.0s done
#2 DONE 0.0s

#3 [internal] load metadata for docker.io/library/alpine:3
#3 ...

#4 [auth] library/golang:pull token for registry-1.docker.io
#4 DONE 0.0s

#5 [auth] library/alpine:pull token for registry-1.docker.io
#5 DONE 0.0s

#6 [internal] load metadata for docker.io/library/golang:1.26-alpine
#6 DONE 4.4s

#3 [internal] load metadata for docker.io/library/alpine:3
#3 DONE 4.4s

#7 [internal] load .dockerignore
#7 transferring context: 2B 0.1s done
#7 DONE 0.1s

#8 [build 1/5] FROM docker.io/library/golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe
#8 resolve docker.io/library/golang:1.26-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe 0.0s done
#8 DONE 0.0s

#9 [stage-1 1/3] FROM docker.io/library/alpine:3@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
#9 resolve docker.io/library/alpine:3@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e 0.0s done
#9 DONE 0.0s

#10 [internal] load build context
#10 transferring context: 3.57kB 0.4s done
#10 DONE 0.5s

#11 [build 2/5] WORKDIR /src
#11 CACHED

#12 [build 3/5] COPY go.mod ./
#12 CACHED

#13 [build 4/5] COPY cmd ./cmd
#13 DONE 0.1s

#14 [build 5/5] RUN CGO_ENABLED=0 go build -o /out/ ./cmd/worker ./cmd/naive ./cmd/backend
#14 DONE 8.2s

#15 [stage-1 2/3] RUN adduser -D app
#15 CACHED

#16 [stage-1 3/3] COPY --from=build /out/ /
#16 CACHED

#17 exporting to image
#17 exporting layers done
#17 exporting manifest sha256:b40dd88c7b65508b188875408fd4fcfebe975cc53c542e0e0ef3777e273e3c20 done
#17 exporting config sha256:f1bc7641550fd12d10fe97ddb06b8050989f824baddac4b4730893891a71c0f7 done
#17 exporting attestation manifest sha256:81435e66f745a62b2ef608c3ec2da9cd198c0dd274041c450a1952e103912f29 0.0s done
#17 exporting manifest list sha256:96378e0c9d9ecf1adf20debaa1183c7f63d291d7c06180d3d2c1a27cbf0e4a9c 0.0s done
#17 naming to docker.io/library/cpguard-demo:latest done
#17 unpacking to docker.io/library/cpguard-demo:latest 0.0s done
#17 DONE 0.1s

#18 resolving provenance for metadata file
#18 DONE 0.0s
 Image cpguard-demo Built 
 Network deploy_default Creating 
 Network deploy_default Created 
 Container deploy-region-c-1 Creating 
 Container deploy-backend-1 Creating 
 Container deploy-region-b-1 Creating 
 Container deploy-canary-1 Creating 
 Container deploy-canary-1 Created 
 Container deploy-region-c-1 Created 
 Container deploy-region-b-1 Created 
 Container deploy-backend-1 Created 
 Container deploy-region-c-1 Starting 
 Container deploy-canary-1 Starting 
 Container deploy-backend-1 Starting 
 Container deploy-region-b-1 Starting 
 Container deploy-region-c-1 Started 
 Container deploy-canary-1 Started 
 Container deploy-backend-1 Started 
 Container deploy-region-b-1 Started 

## Push a
sh scripts/broadcast.sh deploy/configs/bug-a.json
pushed deploy/configs/bug-a.json to all regions
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=8          000
region-b   ok restarts=8          000
region-c   ok restarts=8          000
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=11         000
region-b   ok restarts=11         000
region-c   ok restarts=11         000
sh scripts/broadcast.sh deploy/configs/good.json
pushed deploy/configs/good.json to all regions

## Push b
sh scripts/broadcast.sh deploy/configs/bug-b.json
pushed deploy/configs/bug-b.json to all regions
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=11         000
region-b   ok restarts=11         000
region-c   ok restarts=11         000
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=12         000
region-b   ok restarts=12         000
region-c   ok restarts=12         000
sh scripts/broadcast.sh deploy/configs/good.json
pushed deploy/configs/good.json to all regions

## Push c
sh scripts/broadcast.sh deploy/configs/bug-c.json
pushed deploy/configs/bug-c.json to all regions
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=13         502
region-b   ok restarts=13         000
region-c   ok restarts=13         000
sh scripts/status.sh
REGION     PARENT HEALTH          REAL REQUEST
canary     ok restarts=13         502
region-b   ok restarts=13         502
region-c   ok restarts=13         502
sh scripts/broadcast.sh deploy/configs/good.json
pushed deploy/configs/good.json to all regions
docker compose -f deploy/compose.yaml down
 Container deploy-region-b-1 Stopping 
 Container deploy-region-c-1 Stopping 
 Container deploy-canary-1 Stopping 
 Container deploy-backend-1 Stopping 
 Container deploy-region-b-1 Stopped 
 Container deploy-region-b-1 Removing 
 Container deploy-region-b-1 Removed 
 Container deploy-canary-1 Stopped 
 Container deploy-canary-1 Removing 
 Container deploy-canary-1 Removed 
 Container deploy-region-c-1 Stopped 
 Container deploy-region-c-1 Removing 
 Container deploy-region-c-1 Removed 
 Container deploy-backend-1 Stopped 
 Container deploy-backend-1 Removing 
 Container deploy-backend-1 Removed 
 Network deploy_default Removing 
 Network deploy_default Removed 

## Summary
- A: 3 of 3 regions down in a crash loop; parent health stayed ok.
- B: 3 of 3 regions crashed when a request arrived; parent health stayed ok.
- C: 3 of 3 regions failed without crashing (502; two first timed out).
