# Exercise the production UIA range guards with an in-memory text provider.
# No foreground window, keyboard events or user application is used by this fixture.
Add-Type -TypeDefinition @'
using System;
using System.Windows.Automation.Text;
public class EditFixture {
    public string Text = "", Identity = "original";
    public int Start, End;
    public bool TamperSelection;
}
public class EditFixtureRange {
    public EditFixture State;
    public int Start, End;
    public EditFixtureRange(EditFixture state, int start, int end) { State=state; Start=start; End=end; }
    public string GetText(int limit) {
        if (Start==End) throw new InvalidOperationException("The provider cannot read an empty caret range");
        return State.Text.Substring(Start, Math.Min(End-Start, limit));
    }
    public int CompareEndpoints(TextPatternRangeEndpoint endpoint, EditFixtureRange other, TextPatternRangeEndpoint otherEndpoint) {
        int left=endpoint==TextPatternRangeEndpoint.Start ? Start : End;
        int right=otherEndpoint==TextPatternRangeEndpoint.Start ? other.Start : other.End;
        return left.CompareTo(right);
    }
    public EditFixtureRange Clone() { return new EditFixtureRange(State, Start, End); }
    public void MoveEndpointByRange(TextPatternRangeEndpoint endpoint, EditFixtureRange other, TextPatternRangeEndpoint otherEndpoint) {
        int value = otherEndpoint == TextPatternRangeEndpoint.Start ? other.Start : other.End;
        if (endpoint == TextPatternRangeEndpoint.Start) { Start=value; if (End<Start) End=Start; }
        else { End=value; if (Start>End) Start=End; }
    }
    public EditFixtureRange FindText(string value, bool backwards, bool ignoreCase) {
        string content=State.Text.Substring(Start, End-Start);
        var comparison=ignoreCase ? StringComparison.OrdinalIgnoreCase : StringComparison.Ordinal;
        int found=backwards ? content.LastIndexOf(value, comparison) : content.IndexOf(value, comparison);
        return found<0 ? null : new EditFixtureRange(State, Start+found, Start+found+value.Length);
    }
    public void Select() {
        State.Start=State.TamperSelection ? 0 : Start;
        State.End=State.TamperSelection ? 0 : End;
    }
}
'@ -ReferencedAssemblies UIAutomationClient,UIAutomationTypes

$script:fixture = New-Object EditFixture
function Read-FocusedText {
    $state = $script:fixture
    return [pscustomobject]@{
        identity = $state.Identity; full = $state.Text
        prefix = $state.Text.Substring(0, $state.Start)
        selected = $state.Text.Substring($state.Start, $state.End - $state.Start)
        suffix = $state.Text.Substring($state.End)
        document = [EditFixtureRange]::new($state, 0, $state.Text.Length)
        selection = [EditFixtureRange]::new($state, $state.Start, $state.End)
    }
}
function Assert-Status($reply, [string]$expected) {
    if ($reply.status -cne $expected) { throw "Expected $expected, got $($reply.status)" }
}
function Insert-FixtureText([string]$value) {
    $snapshot = Read-FocusedText
    $script:fixture.Text = $snapshot.prefix + $value + $snapshot.suffix
    $script:fixture.Start = $snapshot.prefix.Length + $value.Length
    $script:fixture.End = $script:fixture.Start
}
function Start-Fixture {
    $script:fixture = New-Object EditFixture
    $script:fixture.Text = 'keep hai giây | old | keep hai giây'
    $script:fixture.Start = $script:fixture.Text.IndexOf('old')
    $script:fixture.End = $script:fixture.Start + 3
    $capture = Invoke-Editor @{command='capture'}
    Assert-Status $capture 'captured'
    Insert-FixtureText 'hai giây'
    Assert-Status (Invoke-Editor @{command='commit'; id=$capture.id; text='hai giây'}) 'tracked'
    return $capture.id
}

# Chromium caret ranges and empty prefixes/suffixes must never receive GetText.
foreach ($case in @(
    @{text=''; offset=0},
    @{text='keep'; offset=0},
    @{text='keep'; offset=4}
)) {
    $script:fixture = New-Object EditFixture
    $script:fixture.Text = $case.text
    $script:fixture.Start = $case.offset
    $script:fixture.End = $case.offset
    $caret = [EditFixtureRange]::new($script:fixture, $case.offset, $case.offset)
    if ((Get-RangeText $caret 2001) -cne '') { throw 'Caret range should be empty' }
    $capture = Invoke-Editor @{command='capture'}
    Assert-Status $capture 'captured'
    Insert-FixtureText 'hai giây'
    Assert-Status (Invoke-Editor @{command='commit'; id=$capture.id; text='hai giây'}) 'tracked'
    Assert-Status (Invoke-Editor @{command='select'; id=$capture.id}) 'selected'
    Insert-FixtureText ''
    Assert-Status (Invoke-Editor @{command='finish'; id=$capture.id; text=''; undo=$true}) 'applied'
    if ($script:fixture.Text -cne $case.text) { throw 'Undo modified surrounding text' }
}

# Select the actual insertion among identical phrases, update it, then restore replaced text.
$id = Start-Fixture
$script:fixture.Start = 0
$script:fixture.End = 0
$selected = Invoke-Editor @{command='select'; id=$id}
Assert-Status $selected 'selected'
if ($selected.text -cne 'old' -or (Read-FocusedText).prefix -cne 'keep hai giây | ') { throw 'Selected the wrong occurrence' }
Insert-FixtureText 'năm giây'
Assert-Status (Invoke-Editor @{command='finish'; id=$id; text='năm giây'; undo=$false}) 'applied'
$selected = Invoke-Editor @{command='select'; id=$id}
Assert-Status $selected 'selected'
Insert-FixtureText $selected.text
Assert-Status (Invoke-Editor @{command='finish'; id=$id; text=$selected.text; undo=$true}) 'applied'
if ($script:fixture.Text -cne 'keep hai giây | old | keep hai giây') { throw 'Undo did not restore the original selection' }
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'changed'

# Edits elsewhere in the same control must prevent any selection or replacement.
$id = Start-Fixture
$script:fixture.Text += ' manual edit'
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'changed'

# A different target is refused without consuming the original tracked range.
$id = Start-Fixture
$script:fixture.Identity = 'different'
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'no_focus'
$script:fixture.Identity = 'original'
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'selected'

# A drifted range containing identical text elsewhere must still be refused.
$id = Start-Fixture
$script:record.range.Start = 5
$script:record.range.End = 5 + 'hai giây'.Length
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'changed'

# Recheck the exact selection after Select, before any keyboard event could be sent.
$id = Start-Fixture
$script:fixture.TamperSelection = $true
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'changed'

# An unverified outcome invalidates the range instead of permitting an unsafe retry.
$id = Start-Fixture
Assert-Status (Invoke-Editor @{command='finish'; id=$id; text='unexpected'; undo=$false}) 'uncertain'
Assert-Status (Invoke-Editor @{command='select'; id=$id}) 'changed'
[Console]::WriteLine('guards passed')
