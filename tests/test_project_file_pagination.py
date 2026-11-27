"""The shared attachment selector must include projects after the first page."""

from fastapi.testclient import TestClient

from fpl_presentation.embedded import prepare
from fpl_presentation.gateway import create_app


def test_attachment_project_list_follows_presentation_pagination(tmp_path):
    root = tmp_path / "presentation"
    host = prepare(root, 19360)
    app = create_app(
        root, port=19360, run_worker=False, embedded_core=host,
        launch_secret="isolated-file-pagination-secret",
    )
    with TestClient(app, base_url="http://127.0.0.1:19360", headers={"Origin": "http://127.0.0.1:19360"}) as client:
        assert client.post("/__desktop/session", headers={"x-fpl-launch": "isolated-file-pagination-secret"}).status_code == 200
        client.headers["X-CSRF-Token"] = client.cookies["dsh_presentation_workshop_csrf"]
        identities = set()
        for index in range(31):
            response = client.post("/v1/presentation-workshop/projects", json={
                "title": f"Attachment project {index}",
                "document": {"version": 3, "width": 1280, "height": 720, "slides": [
                    {"id": "slide1", "background": "#ffffff", "notes": "", "elements": []},
                ]},
            })
            assert response.status_code == 200, response.text
            identities.add(response.json()["id"])
        response = client.get("/v1/app/file-projects")
        assert response.status_code == 200, response.text
        assert {item["id"] for item in response.json()["items"]} == identities
