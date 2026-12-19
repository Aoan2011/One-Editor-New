local oen = require("oen")

oen.commands.register("fixture-hello.hello", function()
  local runs = tonumber(oen.storage.get("runs") or "0") + 1
  oen.storage.set("runs", tostring(runs))
  oen.log("hello run " .. runs)
  oen.ui.notify("info", "Hello from Fixture Hello")
end)
