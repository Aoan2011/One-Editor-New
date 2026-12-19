local oen = require("oen")

oen.log("lazy activated")
oen.commands.register("fixture-lazy.ping", function()
  oen.log("pong")
end)
