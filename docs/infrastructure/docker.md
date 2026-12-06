# Docker Architecture

Each deployable service has a service-local Dockerfile. Images should use pinned base
images and multi-stage builds once source exists. Containers should run as a non-root
user and expose only required ports.
