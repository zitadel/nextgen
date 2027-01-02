"""FastAPI: the same as Starlette."""

from zitadel_auth.integrations.starlette import ZitadelRefused, install, require

__all__ = ["ZitadelRefused", "install", "require"]
