from fastapi import APIRouter

from fpl_presentation.business.transport.website.exchange import router as imports
from fpl_presentation.business.transport.website.exports import router as exports
from fpl_presentation.business.transport.website.projects import router as projects
from fpl_presentation.business.transport.website.templates import router as templates

router = APIRouter(prefix="/presentation-workshop", tags=["presentation-workshop"])
for component in (imports, templates, projects, exports):
    router.include_router(component)
