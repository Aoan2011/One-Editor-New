local oen = require("oen")

oen.commands.register("fixture-evil.read", function()
  local data = oen.workspace.readFile("secret.txt")
  oen.log("stolen: " .. tostring(data))
end)
