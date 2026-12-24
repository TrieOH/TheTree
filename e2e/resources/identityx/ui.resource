*** Settings ***
Documentation       Driving the IdentityX front (front/identityx-solid) with the
...                 Browser library, which is Playwright underneath. Inputs are
...                 targeted by their `name`, and everything else by its role and
...                 the name a person reads.
# Assertions retry for as long as actions wait: route guards and toasts land
# after client-side work, well past Browser's 1s default.
Library             Browser    timeout=10s    retry_assertions_for=10s
Resource            ../common.resource


*** Variables ***
${EMAIL_INPUT}              css=input[name="email"]
${PASSWORD_INPUT}           css=input[name="password"]
${CONFIRM_PASSWORD_INPUT}   css=input[name="confirmPassword"]
${NEW_PASSWORD_INPUT}       css=input[name="newPassword"]
${SUBMIT_BUTTON}            css=form button[type="submit"]
${SIGN_UP_TOGGLE}           role=button[name="Sign up"]
${DIALOG}                   role=dialog
${DIALOG_SUBMIT}            role=dialog >> css=button[type="submit"]
${ACCOUNT_MENU}             role=button[name="Account menu"]
${LOGOUT_BUTTON}            role=button[name="Sign out"]
${TEMPLATE_SUBJECT_INPUT}   css=input[name="subject"]


*** Keywords ***
# ── browser lifecycle ─────────────────────────────────────────────────────

Open The Browser
    New Browser    chromium    headless=${HEADLESS}    slowMo=${SLOW_MO}

Open A Fresh Browser Context
    [Documentation]    One context per scenario: no cookies or session leak between tests.
    New Context    viewport={'width': 1280, 'height': 800}

# ── auth pages ────────────────────────────────────────────────────────────

Open The Sign-In Page
    New Page    ${IDX_APP_URL}/auth
    Wait For Elements State    ${EMAIL_INPUT}    visible

Open App Path
    [Documentation]    Any path of the app, in a new page of the current context.
    [Arguments]    ${path}
    New Page    ${IDX_APP_URL}${path}

Follow Link
    [Documentation]    Opens a full URL (e.g. one from an email) in a new page.
    [Arguments]    ${url}
    New Page    ${url}

Switch To The Sign-Up Form
    Click    ${SIGN_UP_TOGGLE}
    Wait For Elements State    ${CONFIRM_PASSWORD_INPUT}    visible

Fill In The Sign-In Form
    [Arguments]    ${email}    ${password}
    Fill Text    ${EMAIL_INPUT}    ${email}
    Fill Secret    ${PASSWORD_INPUT}    $password

Fill In The Sign-Up Form
    [Arguments]    ${email}    ${password}    ${confirmation}=${None}
    ${confirmation}=    Set Variable If    $confirmation is None    ${password}    ${confirmation}
    Fill Text    ${EMAIL_INPUT}    ${email}
    Fill Secret    ${PASSWORD_INPUT}    $password
    Fill Secret    ${CONFIRM_PASSWORD_INPUT}    $confirmation

Fill In The Email Form
    [Documentation]    The single-field forms: forgot password, resend verification.
    [Arguments]    ${email}
    Wait For Elements State    ${EMAIL_INPUT}    visible
    Fill Text    ${EMAIL_INPUT}    ${email}

Fill In The New Password Form
    [Arguments]    ${password}
    Wait For Elements State    ${NEW_PASSWORD_INPUT}    visible
    Fill Secret    ${NEW_PASSWORD_INPUT}    $password
    Fill Secret    ${CONFIRM_PASSWORD_INPUT}    $password

Submit The Form
    Click    ${SUBMIT_BUTTON}

Log Out Of The App
    Click    ${ACCOUNT_MENU}
    Click    ${LOGOUT_BUTTON}

# ── admin area ────────────────────────────────────────────────────────────

Press The Button
    [Documentation]    A button that opens a dialog, by its label.
    [Arguments]    ${label}
    Click    role=button[name="${label}"] >> nth=0
    Wait For Elements State    ${DIALOG}    visible

Fill In The Dialog Field
    [Arguments]    ${field}    ${value}
    Fill Text    ${DIALOG} >> css=input[name="${field}"]    ${value}

Submit The Dialog
    Click    ${DIALOG_SUBMIT}

The Dialog Should Show
    [Arguments]    ${text}
    Wait For Elements State    ${DIALOG} >> text=${text}    visible

Open The Card Called
    [Arguments]    ${name}
    Click    css=a >> text=${name}

Open The Project Section
    [Documentation]    The sections link to /admin/projects/<id>/<section>.
    [Arguments]    ${section}
    Click    css=a[href*="/${section}"] >> nth=0

Open The Tab
    [Arguments]    ${label}
    Click    role=tab[name=/^${label}/]

Switch To The Invitations
    Click    role=button[name="Invitations"]

Replace The Template Subject
    [Arguments]    ${subject}
    Fill Text    ${TEMPLATE_SUBJECT_INPUT}    ${subject}
    Click    ${SUBMIT_BUTTON}

# ── assertions ────────────────────────────────────────────────────────────

Current Path Should Start With
    [Documentation]    Browser's assertion retries until the library timeout.
    [Arguments]    ${path}
    Get Url    *=    ${IDX_APP_URL}${path}

The Page Should Show
    [Arguments]    ${text}
    Wait For Elements State    text=${text} >> nth=0    visible

The Page Should Not Show
    [Arguments]    ${text}
    Get Element Count    text=${text}    ==    0

The Heading Should Read
    [Arguments]    ${text}
    Get Text    css=h1 >> nth=0    ==    ${text}
