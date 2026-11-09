import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { mockApi, findRequest } from "@/test/mockApi";
import { renderRoute } from "@/test/render";
import { AgentsPage } from "./AgentsPage";

const agent={id:"a1",revision:3,active_version:2,name:"Support",instructions:"Help customers",safety_rules:"Do not request passwords",configured:true};
const routes={
  "GET /api/agents":{body:{agents:[agent],configured:true,can_manage:true}},
  "GET /api/handling-policies":{body:{policies:[],configured:true,can_manage:true}},
  "GET /api/agents/a1/versions":{body:{versions:[{version:2,name:"Support",instructions:"Help customers",safety_rules:"Do not request passwords",knowledge_versions:[],author:"Alex",published_at:"2026-10-15T10:00:00Z",active:true},{version:1,name:"Support",instructions:"Older guidance",safety_rules:"Do not request passwords",knowledge_versions:[],author:"Sam",published_at:"2026-10-14T10:00:00Z",active:false}]}},
};

describe("Agent studio",()=>{
  it("shows the published state, links to the test lab, and publishes the saved draft revision",async()=>{
    const requests=mockApi({...routes,
      "POST /api/agents/a1/publish":{status:201,body:{version:2,message:"Agent version published"}},
    });
    renderRoute("/app/assistant/agents/:agentId","/app/assistant/agents/a1",<AgentsPage/>);
    expect(await screen.findByRole("cell", { name: "Live" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "v2" })).toBeInTheDocument();
    expect(screen.getByRole("link",{name:"Open the test lab"})).toHaveAttribute("href","/app/assistant/test?agent=a1");
    await userEvent.click(screen.getByRole("button",{name:"Publish version"}));
    await waitFor(() => { expect(findRequest(requests,"POST","/api/agents/a1/publish")?.body).toEqual({expected_revision:3}); });
  });

  it("confirms rollback before activating an older version",async()=>{
    const confirm=vi.spyOn(window,"confirm").mockReturnValue(true);
    const requests=mockApi({...routes,"POST /api/agents/a1/rollback":{status:201,body:{active_version:1}}});
    renderRoute("/app/assistant/agents/:agentId","/app/assistant/agents/a1",<AgentsPage/>);
    const rollbackButton=(await screen.findAllByRole("button",{name:"Roll back"})).at(0);
    if (!rollbackButton) throw new Error("rollback action was not rendered");
    await userEvent.click(rollbackButton);
    expect(confirm).toHaveBeenCalledWith(expect.stringContaining("Your draft stays untouched"));
    await waitFor(() => { expect(findRequest(requests,"POST","/api/agents/a1/rollback")?.body).toEqual({version:1}); });
    confirm.mockRestore();
  });

  it("shows the no-published-version empty state",async()=>{
    mockApi({...routes,"GET /api/agents":{body:{agents:[{...agent,active_version:0}],configured:true,can_manage:true}},"GET /api/agents/a1/versions":{body:{versions:[]}}});
    renderRoute("/app/assistant/agents/:agentId","/app/assistant/agents/a1",<AgentsPage/>);
    expect(await screen.findByText("No published version yet. Publish a version to make this agent available to policies.")).toBeInTheDocument();
  });

  it("requires saving guidance changes before opening the test lab",async()=>{
    mockApi(routes);
    renderRoute("/app/assistant/agents/:agentId","/app/assistant/agents/a1",<AgentsPage/>);
    expect(await screen.findByRole("link",{name:"Open the test lab"})).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("Guidance")," Keep answers concise.");
    expect(screen.queryByRole("link",{name:"Open the test lab"})).not.toBeInTheDocument();
    expect(screen.getByRole("button",{name:"Open the test lab"})).toBeDisabled();
    expect(screen.getByText("Save the draft first so the test uses your current guidance and safety rules.")).toBeInTheDocument();
  });
});
