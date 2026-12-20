# Shop Tools (AXiS/3K)

AXiS/3K comes out of a CNC shop, and it brings a little of the shop floor
onto the board. Rev. J. Money's JMSCNC shop builds CNC tools and
**RotatoCAM**, 4-axis rotary CAM, at [jmscnc.com](https://jmscnc.com), and
the board has two built-in tools for callers who run machines, plus signup
questions that can vouch for them.

Neither tool is bound to a key in the shipped menus. Add them to a menu with
`RUN:SHOPCALC` or `RUN:SHOPDIRECTORY`, or list them on the generated door
menu as builtin doors.

## Shop Calculator (`SHOPCALC`)

A calculator for the bench, with:

- spindle RPM and surface speed
- feed and chip load, in inch and metric
- tap drills
- bolt circle hole positions
- inch / mm conversion
- a G-code and M-code list and lookup
- starting carbide surface speeds by material

Results are labelled as starting points, the way a machinist treats a
handbook figure: check them against the tooling and the machine.

## Shop Directory (`SHOPDIRECTORY`)

Lists validated members by the machines, controller and CAM software they
entered, searches by any word, and lets a caller edit their own entry. The
entries are public. A machine owner who answers the shop questions at signup
starts their entry with the machines they named.

## Builtin doors

Both tools can appear on the generated door menu as a door of type
`builtin`, whose `commands[0]` names the board command. A builtin door runs
no program and needs no dropfile:

~~~json
{"name": "Shop Calculator", "type": "builtin", "commands": ["SHOPCALC"]}
~~~

See [Doors](doors/doors.md) and
[Menu Commands Reference](reference/menu-commands.md#shop-tools-axis3k).

## Shop questions at signup (`shopVouch`)

`shopVouch` (off unless set to `true` in `config.json`) adds two yes/no
questions to signup, after the location: "Do you own a CNC machine (router,
mill, lathe, laser or 3D printer)?" and "Are you a RotatoCAM Pro user?".

- A yes to either validates the account at once at `regularUserLevel` and
  keeps it out of the NUV queue.
- Two noes leave the usual review (NUV or the SysOp) in place.
- The answers are kept on the account as `shopAnswers` (SysOp only, never
  shown to callers) and in the log line for the new user.
- A machine owner is also asked, optionally, which machines they run; that
  answer is public and starts their Shop Directory entry.
