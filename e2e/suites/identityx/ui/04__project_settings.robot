*** Settings ***
Documentation       Configuring a project from its admin pages.
Resource            ../../../resources/identityx/steps.resource


*** Test Cases ***
An owner creates an API key through the app
    Given a signed-in user who owns a project
    And they are signed in to the IdentityX app
    When they open their project in the app
    And they open the project's "api-keys" section
    And they create the API key "ui-key" through the app
    Then the new key is shown once

An owner rewrites the verification email subject through the app
    Given a signed-in user who owns a project
    And they are signed in to the IdentityX app
    When they open their project in the app
    And they open the project's "emails" section
    And they change the verification email subject to "Confirm your email from the UI" through the app
    Then they are told "Email template saved."
    And the verification email subject is saved for the project
